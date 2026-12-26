package services

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type SaleService interface {
	FindSales(ctx context.Context, request *models.SaleFilter) ([]*models.Sale, int64, error)
	FindSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error)
	// CreateSale prices a sale (product, variant and wholesale prices, discounts, service charge, tax, fees,
	// rounding) and takes the stock.
	CreateSale(ctx context.Context, tx pgx.Tx, request *models.SaleCreate) (*models.Sale, error)
	// DeleteSale voids a sale: the stock goes back. It returns the receipt number.
	DeleteSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID, actor models.Actor, at time.Time) (string, error)
}

type saleService struct {
	saleRepository  repositories.SaleRepository
	stockRepository repositories.StockRepository
	settingService  SettingService
}

func NewSaleService(
	saleRepository repositories.SaleRepository,
	stockRepository repositories.StockRepository,
	settingService SettingService,
) SaleService {
	return &saleService{
		saleRepository:  saleRepository,
		stockRepository: stockRepository,
		settingService:  settingService,
	}
}

func (q *saleService) FindSales(ctx context.Context, request *models.SaleFilter) ([]*models.Sale, int64, error) {
	ctxt := "SaleService-FindSales"
	response, total, err := q.saleRepository.FindSales(ctx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSales")
	}
	return response, total, err
}

func (q *saleService) FindSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error) {
	ctxt := "SaleService-FindSale"
	response, err := q.saleRepository.FindSale(ctx, tx, branchID, saleID)
	if err != nil && !errors.Is(err, models.ErrSaleNotFound) {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSale")
	}
	return response, err
}

// saleLine is a line of a sale while it is priced.
type saleLine struct {
	request *models.SaleItemRequest
	product *models.SaleProduct
	record  models.SaleItemRecord
}

func (q *saleService) CreateSale(ctx context.Context, tx pgx.Tx, request *models.SaleCreate) (*models.Sale, error) {
	ctxt := "SaleService-CreateSale"
	var (
		store         models.StoreSetting
		serviceCharge models.ServiceChargeSetting
		defaultTax    models.DefaultTaxSetting
		rounding      models.RoundingSetting
	)
	if request.ShiftID != nil {
		if err := repositories.LockShiftForRecord(ctx, tx, request.BranchID, *request.ShiftID); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockShiftForRecord")
			return nil, shiftOfRecord(err)
		}
	}
	for key, into := range map[string]any{
		models.SettingStore:         &store,
		models.SettingServiceCharge: &serviceCharge,
		models.SettingDefaultTax:    &defaultTax,
		models.SettingRounding:      &rounding,
	} {
		if err := q.settingService.FindSetting(ctx, tx, request.BranchID, key, into); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSetting")
			return nil, err
		}
	}

	// lines: price, discount, cost
	var (
		lines     = make([]*saleLine, 0, len(request.Items))
		wanted    = map[uuid.UUID]float64{}
		subtotal  float64
		costTotal float64
	)
	for _, item := range request.Items {
		product, err := q.saleRepository.LockSaleProduct(ctx, tx, request.BranchID, item.ProductID)
		if err != nil {
			if errors.Is(err, models.ErrProductNotFound) {
				return nil, helper.Invalid("items", "Product {id} not found.", "id", item.ProductID.String())
			}
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockSaleProduct")
			return nil, err
		}
		wanted[product.ID] += item.Quantity
		if product.TrackStock && len(product.Ingredients) == 0 && !store.AllowNegativeStock && wanted[product.ID] > product.Stock {
			return nil, helper.Invalid("items", "Only {qty} of {product} left in stock.", "qty", trimNumber(product.Stock), "product", product.Name)
		}
		price, _ := priceOf(product, item.Quantity, item.VariantName)
		if item.UnitPrice != nil {
			price = *item.UnitPrice
		}
		gross := round2(price * item.Quantity)
		discount := discountOf(product.DiscountType, product.DiscountValue, gross)
		if item.DiscountAmount != nil {
			discount = math.Min(*item.DiscountAmount, gross)
		}
		line := &saleLine{request: item, product: product}
		cost, err := unitCostOf(ctx, tx, q.saleRepository, request.BranchID, product, item.Quantity, item.VariantName)
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUnitCostOf")
			return nil, err
		}
		line.record.SaleItem = models.SaleItem{
			ProductID:      &product.ID,
			ProductName:    product.Name,
			Quantity:       item.Quantity,
			UnitPrice:      price,
			DiscountAmount: discount,
			Subtotal:       round2(gross - discount),
		}
		if item.VariantName != "" {
			line.record.VariantName = &item.VariantName
		}
		line.record.CategoryID, line.record.UnitCost = product.CategoryID, cost
		subtotal += line.record.Subtotal
		costTotal += round2(cost * item.Quantity)
		lines = append(lines, line)
	}
	subtotal = round2(subtotal)

	// manual discount on the whole sale
	record := &models.SaleRecord{BranchID: request.BranchID, ShiftID: request.ShiftID}
	discount := math.Min(round2(request.DiscountTotal), subtotal)
	net := subtotal - discount

	// service charge, tax, fees, rounding
	if serviceCharge.IsEnabled {
		record.ServiceCharge = round2(net * serviceCharge.Rate / 100)
	}
	inclusive := false
	if request.TaxID != nil {
		tax, err := q.saleRepository.FindSaleTax(ctx, tx, request.BranchID, *request.TaxID)
		if err != nil {
			if errors.Is(err, models.ErrTaxNotFound) {
				return nil, helper.Invalid("tax_id", "Tax not found.")
			}
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSaleTax")
			return nil, err
		}
		record.TaxID, record.TaxName, record.TaxRate, inclusive = request.TaxID, &tax.Name, tax.Rate, tax.IsInclusive
	} else if defaultTax.IsEnabled {
		record.TaxName, record.TaxRate, inclusive = new("Default tax"), defaultTax.Rate, defaultTax.IsInclusive
	}
	if record.TaxRate > 0 {
		taxable := net + record.ServiceCharge
		if inclusive {
			record.TaxTotal = round2(taxable - taxable/(1+record.TaxRate/100))
		} else {
			record.TaxTotal = round2(taxable * record.TaxRate / 100)
		}
	}
	fees := make([]*models.SaleFee, 0, len(request.FeeIDs))
	for _, feeID := range request.FeeIDs {
		fee, err := q.saleRepository.FindSaleFee(ctx, tx, request.BranchID, feeID)
		if err != nil {
			if errors.Is(err, models.ErrFeeNotFound) {
				return nil, helper.Invalid("fee_ids", "Fee not found.")
			}
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSaleFee")
			return nil, err
		}
		amount := fee.Amount
		if fee.AmountType == "percent" {
			amount = round2(net * amount / 100)
		}
		fees = append(fees, &models.SaleFee{FeeName: fee.Name, Amount: amount})
		record.FeeTotal += amount
	}
	total := net + record.ServiceCharge + record.FeeTotal
	if !inclusive {
		total += record.TaxTotal
	}
	record.Rounding = roundTotal(total, &rounding)
	total = round2(total + record.Rounding)

	// payment and what it costs the store
	paid := total
	if request.PaidAmount != nil {
		paid = *request.PaidAmount
	}
	if paid < total {
		return nil, helper.Invalid("paid_amount", "The amount paid is less than the total.")
	}
	if paid > total {
		record.ChangeAmount = round2(paid - total)
	}
	var err error
	if record.MDRRate, record.MDRAmount, err = mdrOf(ctx, tx, q.saleRepository, request.BranchID, request.PaymentMethod, total); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMDROf")
		return nil, err
	}
	if record.ReceiptNumber = request.ReceiptNumber; record.ReceiptNumber == "" {
		if record.ReceiptNumber, err = q.saleRepository.NextReceiptNumber(ctx, tx, request.BranchID, request.At); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrNextReceiptNumber")
			return nil, err
		}
	}
	record.CreatedAt = request.At
	record.CashierID, record.CashierName = &request.Actor.ID, request.Actor.Name
	record.PaymentMethod = request.PaymentMethod
	record.Subtotal, record.DiscountTotal, record.GrandTotal = subtotal, discount, total
	record.PaidAmount = total
	record.CostTotal, record.Profit = round2(costTotal), new(round2(net-costTotal))
	record.Label, record.Note = optional(request.Label), optional(request.Note)
	if err = q.saleRepository.CreateSale(ctx, tx, record); err != nil {
		if errors.Is(err, models.ErrSaleConflict) {
			return nil, helper.Conflict("A sale with this receipt number already exists.")
		}
		if errors.Is(err, models.ErrReferenceNotFound) {
			return nil, helper.Invalid("shift_id", "Shift not found.")
		}
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSale")
		return nil, err
	}
	for _, line := range lines {
		line.record.SaleID = record.ID
		if err = q.saleRepository.CreateSaleItem(ctx, tx, &line.record); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSaleItem")
			return nil, err
		}
		if err = moveProductStock(ctx, tx, q.stockRepository, line.product, &models.StockChange{
			BranchID:   request.BranchID,
			Change:     -line.request.Quantity,
			Type:       models.StockMovementTypeSale,
			Reference:  record.ReceiptNumber,
			Actor:      request.Actor,
			At:         request.At,
			ReceivedAt: request.ReceivedAt,
		}); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMoveProductStock")
			return nil, err
		}
	}
	for _, fee := range fees {
		if err = q.saleRepository.CreateSaleFee(ctx, tx, record.ID, fee); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSaleFee")
			return nil, err
		}
	}
	response, err := q.saleRepository.FindSale(ctx, tx, request.BranchID, record.ID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSale")
	}
	return response, err
}

func (q *saleService) DeleteSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID, actor models.Actor, at time.Time) (string, error) {
	ctxt := "SaleService-DeleteSale"
	sale, err := q.saleRepository.LockSale(ctx, tx, branchID, saleID)
	if err != nil {
		if !errors.Is(err, models.ErrSaleNotFound) {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockSale")
		}
		return "", err
	}
	items, err := q.saleRepository.FindSoldQuantities(ctx, tx, saleID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSoldQuantities")
		return "", err
	}
	for _, item := range items {
		product, err := q.saleRepository.LockSaleProduct(ctx, tx, branchID, item.ProductID)
		if errors.Is(err, models.ErrProductNotFound) {
			continue // the product was deleted: nothing to give back
		}
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockSaleProduct")
			return "", err
		}
		if err = moveProductStock(ctx, tx, q.stockRepository, product, &models.StockChange{
			BranchID:  branchID,
			Change:    item.Quantity,
			Type:      models.StockMovementTypeVoid,
			Reference: sale.ReceiptNumber,
			Actor:     actor,
			At:        at,
		}); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMoveProductStock")
			return "", err
		}
	}
	if err = q.saleRepository.DeleteSale(ctx, tx, saleID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDeleteSale")
	}
	return sale.ReceiptNumber, err
}
