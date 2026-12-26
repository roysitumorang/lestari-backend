package services

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type ProductService interface {
	FindProducts(
		ctx context.Context,
		request *models.ProductFilter,
	) ([]*models.Product, int64, error)
	FindProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.ProductFilter,
	) (*models.Product, error)
	CreateProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Product,
	) (*models.Product, error)
	UpdateProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Product,
	) (*models.Product, error)
	DeleteProducts(
		ctx context.Context,
		tx pgx.Tx,
		request *models.ProductFilter,
		deletedAt time.Time,
	) error
	// NextSKU is the SKU a new product gets when none is sent.
	NextSKU(
		ctx context.Context,
		branchID uuid.UUID,
	) (string, error)
	// SKUAvailable tells whether no other product of the branch (other than exceptProductID) uses the SKU.
	SKUAvailable(
		ctx context.Context,
		branchID uuid.UUID,
		sku string,
		exceptProductID *uuid.UUID,
	) (bool, error)
}

type productService struct {
	productRepository repositories.ProductRepository
	stockRepository   repositories.StockRepository
}

func NewProductService(
	productRepository repositories.ProductRepository,
	stockRepository repositories.StockRepository,
) ProductService {
	return &productService{
		productRepository: productRepository,
		stockRepository:   stockRepository,
	}
}

func (q *productService) FindProducts(
	ctx context.Context,
	request *models.ProductFilter,
) ([]*models.Product, int64, error) {
	response, total, err := q.productRepository.FindProducts(ctx, request)
	return response, total, err
}

func (q *productService) FindProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.ProductFilter,
) (*models.Product, error) {
	response, err := q.productRepository.FindProduct(ctx, tx, request)
	return response, err
}

// checkReferences makes sure every related row belongs to the same store.
func (q *productService) checkReferences(ctx context.Context, tx pgx.Tx, request *models.Product) error {
	v := &helper.Validation{}
	if request.CategoryID != nil {
		exists, err := repositories.ReferenceExists(ctx, tx, "categories", "store_id", *request.CategoryID, request.StoreID)
		if err != nil {
			return err
		}
		if !exists {
			v.Add("category_id", "Not found.")
		}
	}
	if request.TaxID != nil {
		exists, err := repositories.ReferenceExists(ctx, tx, "taxes", "store_id", *request.TaxID, request.StoreID)
		if err != nil {
			return err
		}
		if !exists {
			v.Add("tax_id", "Not found.")
		}
	}
	return v.Err()
}

func (q *productService) CreateProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Product,
) (*models.Product, error) {
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	if err := q.validate(ctx, tx, request, true); err != nil {
		return nil, err
	}
	response, err := q.productRepository.CreateProduct(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	if err = q.afterCreate(ctx, tx, request, response); err != nil {
		return nil, err
	}
	return response, err
}

func (q *productService) UpdateProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Product,
) (*models.Product, error) {
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	if err := q.validate(ctx, tx, request, false); err != nil {
		return nil, err
	}
	response, err := q.productRepository.UpdateProduct(ctx, tx, request)
	return response, err
}

// DeleteProducts deletes every product of the filter or none: a missing id is ErrProductNotFound.
func (q *productService) DeleteProducts(
	ctx context.Context,
	tx pgx.Tx,
	request *models.ProductFilter,
	deletedAt time.Time,
) error {
	deleted, err := q.productRepository.DeleteProducts(ctx, tx, request, deletedAt)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.ProductIDs)) {
		return models.ErrProductNotFound
	}
	return nil
}
