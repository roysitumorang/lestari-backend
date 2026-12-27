package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type FeeService interface {
	FindFees(
		ctx context.Context,
		request *models.FeeFilter,
	) ([]*models.Fee, int64, error)
	FindFee(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FeeFilter,
	) (*models.Fee, error)
	CreateFee(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Fee,
	) (*models.Fee, error)
	UpdateFee(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Fee,
	) (*models.Fee, error)
	DeleteFees(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FeeFilter,
		deletion *models.Deletion,
	) error
}

type feeService struct {
	feeRepository repositories.FeeRepository
}

func NewFeeService(
	feeRepository repositories.FeeRepository,
) FeeService {
	return &feeService{
		feeRepository: feeRepository,
	}
}

func (q *feeService) FindFees(
	ctx context.Context,
	request *models.FeeFilter,
) ([]*models.Fee, int64, error) {
	response, total, err := q.feeRepository.FindFees(ctx, request)
	return response, total, err
}

func (q *feeService) FindFee(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FeeFilter,
) (*models.Fee, error) {
	response, err := q.feeRepository.FindFee(ctx, tx, request)
	return response, err
}

func (q *feeService) CreateFee(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Fee,
) (*models.Fee, error) {
	if err := q.validate(ctx, tx, request, true); err != nil {
		return nil, err
	}
	response, err := q.feeRepository.CreateFee(ctx, tx, request)
	return response, err
}

func (q *feeService) UpdateFee(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Fee,
) (*models.Fee, error) {
	if err := q.validate(ctx, tx, request, false); err != nil {
		return nil, err
	}
	response, err := q.feeRepository.UpdateFee(ctx, tx, request)
	return response, err
}

// DeleteFees deletes every fee of the filter or none: a missing id is ErrFeeNotFound.
func (q *feeService) DeleteFees(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FeeFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.feeRepository.DeleteFees(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.FeeIDs)) {
		return models.ErrFeeNotFound
	}
	return nil
}
