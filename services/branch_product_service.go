package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type BranchProductService interface {
	FindBranchProducts(
		ctx context.Context,
		request *models.BranchProductFilter,
	) ([]*models.BranchProduct, int64, error)
	FindBranchProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.BranchProductFilter,
	) (*models.BranchProduct, error)
	UpdateBranchProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.BranchProduct,
	) (*models.BranchProduct, error)
	// SyncPrices copies the selling prices of the head office to branches and returns how many products changed.
	SyncPrices(
		ctx context.Context,
		tx pgx.Tx,
		request *models.BranchPriceSync,
	) (int64, error)
}

type branchProductService struct {
	branchProductRepository repositories.BranchProductRepository
}

func NewBranchProductService(
	branchProductRepository repositories.BranchProductRepository,
) BranchProductService {
	return &branchProductService{
		branchProductRepository: branchProductRepository,
	}
}

func (q *branchProductService) FindBranchProducts(
	ctx context.Context,
	request *models.BranchProductFilter,
) ([]*models.BranchProduct, int64, error) {
	response, total, err := q.branchProductRepository.FindBranchProducts(ctx, request)
	return response, total, err
}

func (q *branchProductService) FindBranchProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.BranchProductFilter,
) (*models.BranchProduct, error) {
	response, err := q.branchProductRepository.FindBranchProduct(ctx, tx, request)
	return response, err
}

func (q *branchProductService) UpdateBranchProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.BranchProduct,
) (*models.BranchProduct, error) {
	response, err := q.branchProductRepository.UpdateBranchProduct(ctx, tx, request)
	return response, err
}

func (q *branchProductService) SyncPrices(
	ctx context.Context,
	tx pgx.Tx,
	request *models.BranchPriceSync,
) (int64, error) {
	response, err := q.branchProductRepository.SyncPrices(ctx, tx, request)
	return response, err
}
