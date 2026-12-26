package services

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
)

// validate applies the rules of a product that need more than one attribute: a new product without a SKU gets
// the next automatic one, and a service never tracks stock.
func (q *productService) validate(ctx context.Context, tx pgx.Tx, request *models.Product, create bool) error {
	if create && request.SKU == "" {
		sku, err := q.productRepository.NextSKU(ctx, tx, request.BranchID)
		if err != nil {
			return err
		}
		request.SKU = sku
	}
	if request.ItemType == models.ProductItemTypeService {
		request.TrackStock = false
	}
	return q.checkIngredients(ctx, tx, request)
}

// afterCreate records the opening stock of a new product as its first stock movement.
func (q *productService) afterCreate(ctx context.Context, tx pgx.Tx, request, response *models.Product) error {
	if !response.TrackStock || response.Stock == 0 {
		return nil
	}
	note := models.StockReferenceOpening
	err := q.stockRepository.CreateStockMovement(ctx, tx, &models.StockMovement{
		BranchID:       response.BranchID,
		ProductID:      response.ID,
		Actor:          request.Actor,
		CreatedAt:      request.CreatedAt,
		Type:           models.StockMovementTypeAdjustment,
		Reference:      models.StockReferenceOpening,
		QuantityChange: response.Stock,
		StockAfter:     response.Stock,
		UnitCost:       &response.PurchasePrice,
		ActorName:      request.Actor.Name,
		Note:           &note,
	})
	return err
}

func (q *productService) NextSKU(
	ctx context.Context,
	branchID uuid.UUID,
) (string, error) {
	response, err := q.productRepository.NextSKU(ctx, nil, branchID)
	return response, err
}

func (q *productService) SKUAvailable(
	ctx context.Context,
	branchID uuid.UUID,
	sku string,
	exceptProductID *uuid.UUID,
) (bool, error) {
	exists, err := q.productRepository.SKUExists(ctx, nil, branchID, sku, exceptProductID)
	return !exists, err
}

// setBarcode gives a product a barcode when it has none. A service is not scanned, and of a product with variants the
// variants are.
func (q *productService) setBarcode(ctx context.Context, tx pgx.Tx, request *models.Product) error {
	if request.Barcode != nil && *request.Barcode != "" || request.ItemType == models.ProductItemTypeService || request.HasVariants || len(request.VariantRequests) > 0 {
		return nil
	}
	barcode, err := q.productRepository.NextBarcode(ctx, tx, request.StoreID)
	if err != nil {
		return err
	}
	request.Barcode = &barcode
	return nil
}
