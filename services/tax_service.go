package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type TaxService interface {
	FindTaxes(
		ctx context.Context,
		request *models.TaxFilter,
	) ([]*models.Tax, int64, error)
	FindTax(
		ctx context.Context,
		tx pgx.Tx,
		request *models.TaxFilter,
	) (*models.Tax, error)
	CreateTax(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Tax,
	) (*models.Tax, error)
	UpdateTax(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Tax,
	) (*models.Tax, error)
	DeleteTaxes(
		ctx context.Context,
		tx pgx.Tx,
		request *models.TaxFilter,
		deletion *models.Deletion,
	) error
}

type taxService struct {
	taxRepository repositories.TaxRepository
}

func NewTaxService(
	taxRepository repositories.TaxRepository,
) TaxService {
	return &taxService{
		taxRepository: taxRepository,
	}
}

func (q *taxService) FindTaxes(
	ctx context.Context,
	request *models.TaxFilter,
) ([]*models.Tax, int64, error) {
	response, total, err := q.taxRepository.FindTaxes(ctx, request)
	return response, total, err
}

func (q *taxService) FindTax(
	ctx context.Context,
	tx pgx.Tx,
	request *models.TaxFilter,
) (*models.Tax, error) {
	response, err := q.taxRepository.FindTax(ctx, tx, request)
	return response, err
}

func (q *taxService) CreateTax(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Tax,
) (*models.Tax, error) {
	response, err := q.taxRepository.CreateTax(ctx, tx, request)
	return response, err
}

func (q *taxService) UpdateTax(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Tax,
) (*models.Tax, error) {
	response, err := q.taxRepository.UpdateTax(ctx, tx, request)
	return response, err
}

// DeleteTaxes deletes every tax of the filter or none: a missing id is ErrTaxNotFound.
func (q *taxService) DeleteTaxes(
	ctx context.Context,
	tx pgx.Tx,
	request *models.TaxFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.taxRepository.DeleteTaxes(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.TaxIDs)) {
		return models.ErrTaxNotFound
	}
	return nil
}
