package repositories

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SettingRepository stores the settings of a branch: one JSON document per key.
type SettingRepository interface {
	// FindSetting returns the stored document, or nil when the branch never saved this setting.
	FindSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string) (json.RawMessage, error)
	SaveSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string, value json.RawMessage, updatedAt time.Time) error
	// SyncBranchProfile copies the store profile to the branch: phone and address, and the name unless it is the
	// head office.
	SyncBranchProfile(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, name, phone, address string, updatedAt time.Time) error
	SyncStoreName(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name string, updatedAt time.Time) error
}

type settingRepository struct {
	base
}

func NewSettingRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) SettingRepository {
	return &settingRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

func (q *settingRepository) FindSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string) (json.RawMessage, error) {
	ctxt := "SettingRepository-FindSetting"
	response, err := queryValue[json.RawMessage](ctx, q.reader(tx), ctxt, "SELECT t.value FROM settings t WHERE t.branch_id = $1 AND t.key = $2", branchID, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return response, err
}

func (q *settingRepository) SaveSetting(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, key string, value json.RawMessage, updatedAt time.Time) error {
	ctxt := "SettingRepository-SaveSetting"
	before, err := queryValue[json.RawMessage](ctx, tx, ctxt, "SELECT t.value FROM settings t WHERE t.branch_id = $1 AND t.key = $2 FOR NO KEY UPDATE", branchID, key)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err = execute(ctx, tx, ctxt, `INSERT INTO settings (
		branch_id
		, key
		, value
		, created_by
		, created_at
		, updated_by
		, updated_at
	) VALUES ($1, $2, $3::jsonb, $5, $4, $5, $4)
	ON CONFLICT (branch_id, key) DO UPDATE SET
		value = EXCLUDED.value
		, updated_at = EXCLUDED.updated_at
		, updated_by = EXCLUDED.updated_by`, branchID, key, value, updatedAt, by(ctx)); err != nil {
		return err
	}
	var old, current map[string]any
	_ = json.Unmarshal(before, &old)
	_ = json.Unmarshal(value, &current)
	changed := changedAttributes(old, current)
	if len(changed) == 0 {
		return nil
	}
	return logChange(ctx, tx, ctxt, auditUpdated, "settings", "", updatedAt, &auditRow{ID: branchID, Document: map[string]any{"name": key}}, changed)
}

func (q *settingRepository) SyncBranchProfile(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, name, phone, address string, updatedAt time.Time) error {
	ctxt := "SettingRepository-SyncBranchProfile"
	_, err := execute(ctx, tx, ctxt, `UPDATE branches SET
		name = CASE WHEN is_head_office THEN name ELSE $2 END
		, phone = COALESCE(NULLIF($3, ''), phone)
		, address = COALESCE(NULLIF($4, ''), address)
		, updated_at = $5
		, updated_by = $6
	WHERE id = $1`, branchID, name, phone, address, updatedAt, by(ctx))
	return err
}

func (q *settingRepository) SyncStoreName(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name string, updatedAt time.Time) error {
	ctxt := "SettingRepository-SyncStoreName"
	_, err := execute(ctx, tx, ctxt, "UPDATE stores SET name = $2, updated_at = $3, updated_by = $4 WHERE id = $1 AND name <> $2", storeID, name, updatedAt, by(ctx))
	return err
}
