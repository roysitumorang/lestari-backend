package services

import (
	"context"
	"slices"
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
	if request.ParentID != nil {
		return q.createVariant(ctx, tx, request)
	}
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	if err := q.validate(ctx, tx, request, true); err != nil {
		return nil, err
	}
	if len(request.VariantRequests) > 0 {
		// the stock is that of its variants
		request.Stock = 0
	}
	if err := q.setBarcode(ctx, tx, request); err != nil {
		return nil, err
	}
	response, err := q.productRepository.CreateProduct(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	if len(request.VariantRequests) == 0 {
		return response, q.afterCreate(ctx, tx, request, response)
	}
	if err = q.saveVariants(ctx, tx, response, request.VariantRequests, request.Actor, request.UpdatedAt); err != nil {
		return nil, err
	}
	return q.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(request.BranchID).WithProductIDs(response.ID))
}

// UpdateProduct changes a product. A parent passes its shared attributes on to its variants, and saves them too when
// they are in the request; of a variant only its own attributes change.
func (q *productService) UpdateProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Product,
) (*models.Product, error) {
	filter := models.NewProductFilter().WithBranchIDs(request.BranchID)
	if request.ParentID != nil {
		parent, err := q.productRepository.FindProduct(ctx, tx, filter.WithProductIDs(*request.ParentID))
		if err != nil {
			return nil, err
		}
		if err = q.setBarcode(ctx, tx, request.Inherit(parent)); err != nil {
			return nil, err
		}
		return q.productRepository.UpdateProduct(ctx, tx, request)
	}
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	if err := q.validate(ctx, tx, request, false); err != nil {
		return nil, err
	}
	if err := q.setBarcode(ctx, tx, request); err != nil {
		return nil, err
	}
	response, err := q.productRepository.UpdateProduct(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	if response.HasVariants {
		if err = q.productRepository.UpdateInherited(ctx, tx, response.ID, response.BranchID, request.UpdatedAt); err != nil {
			return nil, err
		}
	}
	if request.VariantRequests == nil {
		return response, nil
	}
	if err = q.saveVariants(ctx, tx, response, request.VariantRequests, request.Actor, request.UpdatedAt); err != nil {
		return nil, err
	}
	return q.FindProduct(ctx, tx, filter.WithProductIDs(response.ID))
}

// DeleteProducts deletes every product of the filter with its variants, or none: a missing id is ErrProductNotFound. A
// variant that records refer to is only deleted with its parent.
func (q *productService) DeleteProducts(
	ctx context.Context,
	tx pgx.Tx,
	request *models.ProductFilter,
	deletedAt time.Time,
) error {
	var variantIDs, parentIDs []uuid.UUID
	for _, productID := range request.ProductIDs {
		product, err := q.productRepository.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(request.BranchIDs...).WithProductIDs(productID))
		if err != nil {
			return err
		}
		if product.ParentID != nil && !slices.Contains(request.ProductIDs, *product.ParentID) {
			variantIDs, parentIDs = append(variantIDs, productID), append(parentIDs, *product.ParentID)
		}
	}
	if len(variantIDs) > 0 {
		if err := q.checkRemovable(ctx, tx, variantIDs...); err != nil {
			return err
		}
	}
	deleted, err := q.productRepository.DeleteProducts(ctx, tx, request, deletedAt)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.ProductIDs)) {
		return models.ErrProductNotFound
	}
	if len(parentIDs) == 0 {
		return nil
	}
	return q.productRepository.SetHasVariants(ctx, tx, deletedAt, parentIDs...)
}
