package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/i18n"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type DataResetService interface {
	// ResetData deletes the chosen data of a branch in a background job and notifies the branch when it is done.
	ResetData(ctx context.Context, request *models.DataReset) (*models.JobResponse, error)
}

type dataResetService struct {
	storeRepository        repositories.StoreRepository
	notificationRepository repositories.NotificationRepository
	jobService             JobService
}

func NewDataResetService(
	storeRepository repositories.StoreRepository,
	notificationRepository repositories.NotificationRepository,
	jobService JobService,
) DataResetService {
	response := &dataResetService{
		storeRepository:        storeRepository,
		notificationRepository: notificationRepository,
		jobService:             jobService,
	}
	jobService.Handle(models.JobKindResetData, response.runResetData)
	return response
}

func (q *dataResetService) ResetData(ctx context.Context, request *models.DataReset) (*models.JobResponse, error) {
	ctxt := "DataResetService-ResetData"
	payload, err := json.Marshal(request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMarshal")
		return nil, err
	}
	response, err := q.jobService.StartJob(ctx, &models.Job{StoreID: request.StoreID, Kind: models.JobKindResetData, Payload: payload, CreatedAt: request.At})
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrStartJob")
	}
	return response, err
}

// runResetData deletes what existed when the owner asked for it.
func (q *dataResetService) runResetData(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error) {
	request := &models.DataReset{}
	if err := json.Unmarshal(job.Payload, request); err != nil {
		return nil, err
	}
	deleted, err := q.storeRepository.ResetData(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	return deleted, q.notificationRepository.CreateNotification(ctx, tx, models.NewNotification(request.StoreID, &request.BranchID,
		i18n.Tr("Data reset finished"), i18n.Tr("The data you selected has been deleted."), "", time.Now()))
}
