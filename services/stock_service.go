package services

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

const (
	stockReferenceAdjustment  = "Manual adjustment"
	stockReferenceImport      = "Stock import"
	stockReferenceProductEdit = "Product edit"
)

type StockService interface {
	FindStocks(
		ctx context.Context,
		request *models.StockFilter,
	) ([]*models.Stock, int64, error)
	FindStock(
		ctx context.Context,
		tx pgx.Tx,
		request *models.StockFilter,
	) (*models.Stock, error)
	// ChangeStock adds to (or, with a negative change, takes from) the stock of a product and records the movement.
	ChangeStock(
		ctx context.Context,
		tx pgx.Tx,
		request *models.StockChange,
	) (float64, error)
	// AdjustStock sets, adds to or subtracts from the stock of one product.
	AdjustStock(
		ctx context.Context,
		tx pgx.Tx,
		request *models.StockAdjustment,
	) error
	// ImportStock makes the stock of the product with the row's SKU equal to the row's stock.
	ImportStock(
		ctx context.Context,
		tx pgx.Tx,
		request *models.StockImport,
	) error
	FindStockMovements(
		ctx context.Context,
		request *models.StockMovementFilter,
	) ([]*models.StockMovement, int64, error)
	// RecalculateStocks rebuilds the stock of a branch from its movements in a background job.
	RecalculateStocks(
		ctx context.Context,
		storeID,
		branchID uuid.UUID,
		at time.Time,
	) (*models.JobResponse, error)
}

type stockService struct {
	stockRepository   repositories.StockRepository
	productRepository repositories.ProductRepository
	jobService        JobService
}

func NewStockService(
	stockRepository repositories.StockRepository,
	productRepository repositories.ProductRepository,
	jobService JobService,
) StockService {
	response := &stockService{
		stockRepository:   stockRepository,
		productRepository: productRepository,
		jobService:        jobService,
	}
	jobService.Handle(models.JobKindStockRecalculate, response.runRecalculateStocks)
	return response
}

func (q *stockService) FindStocks(
	ctx context.Context,
	request *models.StockFilter,
) ([]*models.Stock, int64, error) {
	response, total, err := q.stockRepository.FindStocks(ctx, request)
	return response, total, err
}

func (q *stockService) FindStock(
	ctx context.Context,
	tx pgx.Tx,
	request *models.StockFilter,
) (*models.Stock, error) {
	response, err := q.stockRepository.FindStock(ctx, tx, request)
	return response, err
}

func (q *stockService) ChangeStock(
	ctx context.Context,
	tx pgx.Tx,
	request *models.StockChange,
) (float64, error) {
	response, err := q.stockRepository.ChangeStock(ctx, tx, request)
	return response, err
}

func (q *stockService) AdjustStock(
	ctx context.Context,
	tx pgx.Tx,
	request *models.StockAdjustment,
) error {
	ctxt := "StockService-AdjustStock"
	current, err := q.stockRepository.LockStock(ctx, tx, request.BranchID, request.ProductID)
	if err != nil {
		return err
	}
	change := request.Quantity
	switch request.Mode {
	case models.StockAdjustmentModeSet:
		change = request.Quantity - current
	case models.StockAdjustmentModeSubtract:
		change = -request.Quantity
	}
	if change == 0 {
		return nil
	}
	// only received units carry a cost
	var unitCost *float64
	if request.Mode == models.StockAdjustmentModeAdd {
		unitCost = request.UnitCost
	}
	note := strings.TrimSpace(request.Note)
	if request.Reason != "" {
		note = strings.TrimSpace(request.Reason + ": " + note)
	}
	if _, err = q.stockRepository.ChangeStock(ctx, tx, &models.StockChange{
		BranchID:  request.BranchID,
		ProductID: request.ProductID,
		Change:    change,
		Type:      models.StockMovementTypeAdjustment,
		Reference: stockReferenceAdjustment,
		UnitCost:  unitCost,
		Actor:     request.Actor,
		Note:      note,
		At:        request.At,
	}); err != nil {
		return err
	}
	if unitCost == nil || change <= 0 {
		return nil
	}
	if err = q.stockRepository.AverageUnitCost(ctx, tx, request.BranchID, request.ProductID, change, *unitCost, request.At); err != nil {
		helper.LogError(ctx, err, ctxt, "ErrAverageUnitCost")
	}
	return err
}

func (q *stockService) ImportStock(
	ctx context.Context,
	tx pgx.Tx,
	request *models.StockImport,
) error {
	ctxt := "StockService-ImportStock"
	product, err := q.productRepository.FindProduct(
		ctx,
		tx,
		models.NewProductFilter().
			WithBranchIDs(request.BranchID).
			WithSKU(request.SKU).
			WithSellable(true),
	)
	if err != nil {
		return err
	}
	if request.UnitCost != nil {
		if err = q.stockRepository.SetUnitCost(ctx, tx, request.BranchID, product.ID, *request.UnitCost, request.At); err != nil {
			return err
		}
	}
	if *request.Stock == product.Stock {
		return nil
	}
	if _, err = q.stockRepository.ChangeStock(ctx, tx, &models.StockChange{
		BranchID:  request.BranchID,
		ProductID: product.ID,
		Change:    *request.Stock - product.Stock,
		Type:      models.StockMovementTypeAdjustment,
		Reference: stockReferenceImport,
		UnitCost:  request.UnitCost,
		Actor:     request.Actor,
		Note:      request.Note,
		At:        request.At,
	}); err != nil {
		helper.LogError(ctx, err, ctxt, "ErrChangeStock")
	}
	return err
}

func (q *stockService) FindStockMovements(
	ctx context.Context,
	request *models.StockMovementFilter,
) ([]*models.StockMovement, int64, error) {
	response, total, err := q.stockRepository.FindStockMovements(ctx, request)
	return response, total, err
}

func (q *stockService) RecalculateStocks(
	ctx context.Context,
	storeID,
	branchID uuid.UUID,
	at time.Time,
) (*models.JobResponse, error) {
	response, err := q.jobService.StartJob(ctx, &models.Job{
		StoreID:   storeID,
		Kind:      models.JobKindStockRecalculate,
		Payload:   []byte(helper.Sprintf(`{"branch_id":%q}`, branchID.String())),
		CreatedAt: at,
	})
	return response, err
}

func (q *stockService) runRecalculateStocks(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error) {
	var payload struct {
		BranchID uuid.UUID `json:"branch_id"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, err
	}
	updated, err := q.stockRepository.RecalculateStocks(ctx, tx, payload.BranchID, time.Now())
	return map[string]int64{"updated": updated}, err
}
