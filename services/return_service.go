package services

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type ReturnService interface {
	FindReturns(ctx context.Context, request *models.ReturnFilter) ([]*models.Return, int64, error)
	FindReturn(ctx context.Context, tx pgx.Tx, branchID, returnID uuid.UUID) (*models.Return, error)
	// CreateReturn records goods coming back from a customer: the stock goes up.
	CreateReturn(ctx context.Context, tx pgx.Tx, request *models.ReturnCreate) (*models.Return, error)
}

type returnService struct {
	returnRepository repositories.ReturnRepository
	saleRepository   repositories.SaleRepository
	stockRepository  repositories.StockRepository
}

func NewReturnService(
	returnRepository repositories.ReturnRepository,
	saleRepository repositories.SaleRepository,
	stockRepository repositories.StockRepository,
) ReturnService {
	return &returnService{
		returnRepository: returnRepository,
		saleRepository:   saleRepository,
		stockRepository:  stockRepository,
	}
}

func (q *returnService) FindReturns(ctx context.Context, request *models.ReturnFilter) ([]*models.Return, int64, error) {
	response, total, err := q.returnRepository.FindReturns(ctx, request)
	return response, total, err
}

func (q *returnService) FindReturn(ctx context.Context, tx pgx.Tx, branchID, returnID uuid.UUID) (*models.Return, error) {
	response, err := q.returnRepository.FindReturn(ctx, tx, branchID, returnID)
	return response, err
}

func (q *returnService) CreateReturn(ctx context.Context, tx pgx.Tx, request *models.ReturnCreate) (*models.Return, error) {
	ctxt := "ReturnService-CreateReturn"
	// a phone sends its refunds after the shift, which may be closed by then
	if request.ShiftID != nil && request.ReceivedAt.IsZero() {
		if err := repositories.LockShiftForRecord(ctx, tx, request.BranchID, *request.ShiftID); err != nil {
			helper.LogError(ctx, err, ctxt, "ErrLockShiftForRecord")
			return nil, shiftOfRecord(err)
		}
	}
	if _, err := q.returnRepository.FindReceiptNumber(ctx, tx, request.BranchID, request.SaleID); err != nil {
		return nil, err
	}
	returnNumber, err := q.returnRepository.NextReturnNumber(ctx, tx, request.BranchID, request.At)
	if err != nil {
		return nil, err
	}
	returnID, err := q.returnRepository.CreateReturn(ctx, tx, request, returnNumber)
	if err != nil {
		return nil, err
	}
	var (
		total float64
		added int
	)
	for i, item := range request.Items {
		if item == nil {
			continue
		}
		line, err := q.returnRepository.FindSaleLine(ctx, tx, request.SaleID, item.ProductID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err != nil || item.Quantity <= 0 {
			return nil, helper.Invalid("items", "Row {row}: the product is not on this sale or the quantity is invalid.", "row", i+1)
		}
		returned, err := q.returnRepository.FindReturnedQuantity(ctx, tx, request.SaleID, item.ProductID, returnID)
		if err != nil {
			return nil, err
		}
		if item.Quantity > line.Quantity-returned {
			return nil, helper.Invalid("items", "Row {row}: only {qty} can still be returned.", "row", i+1, "qty", trimNumber(line.Quantity-returned))
		}
		subtotal := round2(item.Quantity * line.UnitPrice)
		if err = q.returnRepository.CreateReturnItem(ctx, tx, returnID, &models.ReturnItem{
			ProductID:   &item.ProductID,
			ProductName: line.ProductName,
			Quantity:    item.Quantity,
			UnitPrice:   line.UnitPrice,
			Subtotal:    subtotal,
		}); err != nil {
			return nil, err
		}
		change := &models.StockChange{
			BranchID:   request.BranchID,
			ProductID:  item.ProductID,
			Change:     item.Quantity,
			Type:       models.StockMovementTypeReturn,
			Reference:  returnNumber,
			Actor:      request.Actor,
			At:         request.At,
			ReceivedAt: request.ReceivedAt,
		}
		if product, findErr := q.saleRepository.LockSaleProduct(ctx, tx, request.BranchID, item.ProductID); findErr == nil {
			err = moveProductStock(ctx, tx, q.stockRepository, product, change)
		} else if !errors.Is(findErr, models.ErrProductNotFound) {
			err = findErr
		}
		if err != nil {
			return nil, err
		}
		total += subtotal
		added++
	}
	if added == 0 {
		return nil, helper.Invalid("items", "Add at least one item to return.")
	}
	if err = q.returnRepository.SetRefundAmount(ctx, tx, returnID, total); err != nil {
		return nil, err
	}
	response, err := q.returnRepository.FindReturn(ctx, tx, request.BranchID, returnID)
	return response, err
}
