package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type CashDrawerService interface {
	FindCashDrawers(
		ctx context.Context,
		request *models.CashDrawerFilter,
	) ([]*models.CashDrawer, int64, error)
	FindCashDrawer(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CashDrawerFilter,
	) (*models.CashDrawer, error)
	CreateCashDrawer(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CashDrawer,
	) (*models.CashDrawer, error)
	UpdateCashDrawer(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CashDrawer,
	) (*models.CashDrawer, error)
	DeleteCashDrawers(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CashDrawerFilter,
		deletion *models.Deletion,
	) error
}

type cashDrawerService struct {
	cashDrawerRepository repositories.CashDrawerRepository
}

func NewCashDrawerService(
	cashDrawerRepository repositories.CashDrawerRepository,
) CashDrawerService {
	return &cashDrawerService{
		cashDrawerRepository: cashDrawerRepository,
	}
}

func (q *cashDrawerService) FindCashDrawers(
	ctx context.Context,
	request *models.CashDrawerFilter,
) ([]*models.CashDrawer, int64, error) {
	response, total, err := q.cashDrawerRepository.FindCashDrawers(ctx, request)
	return response, total, err
}

func (q *cashDrawerService) FindCashDrawer(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CashDrawerFilter,
) (*models.CashDrawer, error) {
	response, err := q.cashDrawerRepository.FindCashDrawer(ctx, tx, request)
	return response, err
}

func (q *cashDrawerService) CreateCashDrawer(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CashDrawer,
) (*models.CashDrawer, error) {
	response, err := q.cashDrawerRepository.CreateCashDrawer(ctx, tx, request)
	return response, err
}

func (q *cashDrawerService) UpdateCashDrawer(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CashDrawer,
) (*models.CashDrawer, error) {
	response, err := q.cashDrawerRepository.UpdateCashDrawer(ctx, tx, request)
	return response, err
}

// DeleteCashDrawers deletes every cash drawer of the filter or none: a missing id is ErrCashDrawerNotFound.
func (q *cashDrawerService) DeleteCashDrawers(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CashDrawerFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.cashDrawerRepository.DeleteCashDrawers(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.CashDrawerIDs)) {
		return models.ErrCashDrawerNotFound
	}
	return nil
}
