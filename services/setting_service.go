package services

import (
	"context"
	"maps"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type SettingService interface {
	// FindSetting fills `into` (a pointer from models.NewSetting, or to the same type) with the defaults of the
	// setting overlaid by what the branch saved.
	FindSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string, into any) error
	// UpdateSetting changes the attributes of the patch and returns the setting as it is afterwards. When no
	// value differs from the stored one nothing is written.
	UpdateSetting(ctx context.Context, tx pgx.Tx, request *models.SettingUpdate) (any, error)
}

type settingService struct {
	settingRepository repositories.SettingRepository
	storeRepository   repositories.StoreRepository
}

func NewSettingService(
	settingRepository repositories.SettingRepository,
	storeRepository repositories.StoreRepository,
) SettingService {
	return &settingService{
		settingRepository: settingRepository,
		storeRepository:   storeRepository,
	}
}

// marshalSetting renders a setting as the document that is stored: the typed value overlaid by overlays, in
// order. A nil value in an overlay clears an attribute.
func marshalSetting(setting any, overlays ...map[string]any) (json.RawMessage, error) {
	raw, err := json.Marshal(setting)
	if err != nil {
		return nil, err
	}
	document := map[string]any{}
	if err = json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	for _, overlay := range overlays {
		maps.Copy(document, overlay)
	}
	return json.Marshal(document)
}

func (q *settingService) FindSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string, into any) error {
	stored, err := q.settingRepository.FindSetting(ctx, tx, branchID, key)
	if err != nil {
		return err
	}
	defaults := models.NewSetting(key)
	if defaults == nil {
		return models.ErrSettingUnknown
	}
	// defaults first, so `into` may be a fresh zero value
	raw, err := json.Marshal(defaults)
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err == nil && stored != nil {
		err = json.Unmarshal(stored, into)
	}
	return err
}

func (q *settingService) UpdateSetting(ctx context.Context, tx pgx.Tx, request *models.SettingUpdate) (any, error) {
	defaults := models.NewSetting(request.Key)
	if defaults == nil {
		return nil, models.ErrSettingUnknown
	}
	stored, err := q.settingRepository.FindSetting(ctx, tx, request.BranchID, request.Key)
	if err != nil {
		return nil, err
	}
	saved := map[string]any{}
	if stored != nil {
		if err = json.Unmarshal(stored, &saved); err != nil {
			return nil, err
		}
	}
	current, err := marshalSetting(defaults, saved)
	if err != nil {
		return nil, err
	}
	value, err := marshalSetting(defaults, saved, request.Patch)
	if err != nil {
		return nil, err
	}
	response := models.NewSetting(request.Key)
	if err = json.Unmarshal(value, response); err != nil {
		return nil, err
	}
	// both documents are marshalled from maps, so equal settings are equal bytes
	if stored != nil && string(current) == string(value) {
		return response, nil
	}
	if err = q.settingRepository.SaveSetting(ctx, tx, request.BranchID, request.Key, value, request.At); err != nil {
		return nil, err
	}
	if store, ok := response.(*models.StoreSetting); ok && store.Name != "" {
		// the store profile names the branch and, at the head office, the store
		if err = q.settingRepository.SyncBranchProfile(ctx, tx, request.BranchID, store.Name, deref(store.Phone), deref(store.Address), request.At); err != nil {
			return nil, err
		}
		if request.BranchID == request.HeadOfficeID {
			if err = q.settingRepository.SyncStoreName(ctx, tx, request.StoreID, store.Name, request.At); err != nil {
				return nil, err
			}
		}
	}
	return response, nil
}
