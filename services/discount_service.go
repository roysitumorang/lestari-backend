package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type DiscountService interface {
	FindDiscounts(
		ctx context.Context,
		request *models.DiscountFilter,
	) ([]*models.Discount, int64, error)
	FindDiscount(
		ctx context.Context,
		tx pgx.Tx,
		request *models.DiscountFilter,
	) (*models.Discount, error)
	CreateDiscount(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Discount,
	) (*models.Discount, error)
	UpdateDiscount(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Discount,
	) (*models.Discount, error)
	DeleteDiscounts(
		ctx context.Context,
		tx pgx.Tx,
		request *models.DiscountFilter,
		deletion *models.Deletion,
	) error
}

type discountService struct {
	discountRepository repositories.DiscountRepository
}

func NewDiscountService(
	discountRepository repositories.DiscountRepository,
) DiscountService {
	return &discountService{
		discountRepository: discountRepository,
	}
}

func (q *discountService) FindDiscounts(
	ctx context.Context,
	request *models.DiscountFilter,
) ([]*models.Discount, int64, error) {
	response, total, err := q.discountRepository.FindDiscounts(ctx, request)
	return response, total, err
}

func (q *discountService) FindDiscount(
	ctx context.Context,
	tx pgx.Tx,
	request *models.DiscountFilter,
) (*models.Discount, error) {
	response, err := q.discountRepository.FindDiscount(ctx, tx, request)
	return response, err
}

func (q *discountService) CreateDiscount(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Discount,
) (*models.Discount, error) {
	if err := q.validate(ctx, tx, request, true); err != nil {
		return nil, err
	}
	response, err := q.discountRepository.CreateDiscount(ctx, tx, request)
	return response, err
}

func (q *discountService) UpdateDiscount(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Discount,
) (*models.Discount, error) {
	if err := q.validate(ctx, tx, request, false); err != nil {
		return nil, err
	}
	response, err := q.discountRepository.UpdateDiscount(ctx, tx, request)
	return response, err
}

// DeleteDiscounts deletes every discount of the filter or none: a missing id is ErrDiscountNotFound.
func (q *discountService) DeleteDiscounts(
	ctx context.Context,
	tx pgx.Tx,
	request *models.DiscountFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.discountRepository.DeleteDiscounts(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.DiscountIDs)) {
		return models.ErrDiscountNotFound
	}
	return nil
}
