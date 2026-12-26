package services

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/i18n"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

// SyncService keeps cashier apps that work offline and the server in step.
type SyncService interface {
	// Download gathers what a phone needs to sell offline; since is the time of its last download.
	Download(ctx context.Context, storeID, branchID uuid.UUID, since, at time.Time) (*models.SyncDownload, error)
	// SaveShift, SaveSale and SaveReturn store one record of a phone and answer
	// models.SyncStatusCreated, or models.SyncStatusDuplicate when an earlier request already stored it.
	SaveShift(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncShift) (string, error)
	// SaveSale accepts a sale even when the stock does not cover it, because the goods have left the shop; the
	// store then gets a notification.
	SaveSale(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncSale) (string, error)
	SaveReturn(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncReturn) (string, error)
}

type syncService struct {
	syncRepository         repositories.SyncRepository
	saleRepository         repositories.SaleRepository
	stockRepository        repositories.StockRepository
	notificationRepository repositories.NotificationRepository
	returnService          ReturnService
	settingService         SettingService
}

func NewSyncService(
	syncRepository repositories.SyncRepository,
	saleRepository repositories.SaleRepository,
	stockRepository repositories.StockRepository,
	notificationRepository repositories.NotificationRepository,
	returnService ReturnService,
	settingService SettingService,
) SyncService {
	return &syncService{
		syncRepository:         syncRepository,
		saleRepository:         saleRepository,
		stockRepository:        stockRepository,
		notificationRepository: notificationRepository,
		returnService:          returnService,
		settingService:         settingService,
	}
}

func (q *syncService) Download(ctx context.Context, storeID, branchID uuid.UUID, since, at time.Time) (response *models.SyncDownload, err error) {
	ctxt := "SyncService-Download"
	response = &models.SyncDownload{SyncedAt: at, IsFull: since.IsZero(), DeletedProductIDs: []uuid.UUID{}, Settings: &models.SyncSettings{}}
	if !since.IsZero() {
		since = since.Add(-models.SyncOverlap)
		if response.DeletedProductIDs, err = q.syncRepository.FindDeletedProductIDs(ctx, storeID, since); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindDeletedProductIDs")
			return nil, err
		}
	}
	if response.Products, err = q.syncRepository.FindProducts(ctx, branchID, since); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindProducts")
		return nil, err
	}
	if response.Categories, err = q.syncRepository.FindCategories(ctx, storeID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindCategories")
		return nil, err
	}
	if response.Taxes, err = q.syncRepository.FindTaxes(ctx, storeID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindTaxes")
		return nil, err
	}
	if response.Discounts, err = q.syncRepository.FindDiscounts(ctx, storeID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindDiscounts")
		return nil, err
	}
	if response.Fees, err = q.syncRepository.FindFees(ctx, branchID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindFees")
		return nil, err
	}
	if response.PaymentMethods, err = q.syncRepository.FindPaymentMethods(ctx, branchID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindPaymentMethods")
		return nil, err
	}
	if response.CashDrawers, err = q.syncRepository.FindCashDrawers(ctx, branchID); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindCashDrawers")
		return nil, err
	}
	for key, into := range map[string]any{
		models.SettingStore:         &response.Settings.Store,
		models.SettingReceipt:       &response.Settings.Receipt,
		models.SettingDefaultTax:    &response.Settings.DefaultTax,
		models.SettingServiceCharge: &response.Settings.ServiceCharge,
		models.SettingRounding:      &response.Settings.Rounding,
	} {
		if err = q.settingService.FindSetting(ctx, nil, branchID, key, into); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSetting")
			return nil, err
		}
	}
	return response, nil
}

// begin locks a record and tells whether it is already stored, so sending it twice is safe.
func (q *syncService) begin(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, kind string, id uuid.UUID) (exists bool, err error) {
	ctxt := "SyncService-begin"
	if id == uuid.Nil() {
		return false, helper.Invalid("id", "Required")
	}
	if err = q.syncRepository.LockRecord(ctx, tx, id); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockRecord")
		return false, err
	}
	if exists, err = q.syncRepository.RecordExists(ctx, tx, kind, sender.BranchID, id); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrRecordExists")
	}
	return exists, err
}

// checkTime refuses a record without a time or from the future: a phone with a wrong clock would put its sales on
// the wrong day.
func checkTime(v *helper.Validation, key string, value, now time.Time) {
	switch {
	case value.IsZero():
		v.Add(key, "Required")
	case value.After(now.Add(24 * time.Hour)):
		v.Add(key, "This time is in the future. Check the clock of the phone.")
	}
}

func (q *syncService) SaveShift(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncShift) (string, error) {
	ctxt := "SyncService-SaveShift"
	exists, err := q.begin(ctx, tx, sender, models.SyncKindShift, request.ID)
	if err != nil {
		return "", err
	}
	if exists {
		open, err := q.syncRepository.LockOpenShift(ctx, tx, sender.BranchID, request.ID)
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockOpenShift")
			return "", err
		}
		if !open {
			return models.SyncStatusDuplicate, nil
		}
	}
	if err = checkShift(request, sender.At); err != nil {
		return "", err
	}
	if !exists {
		if err = q.syncRepository.CreateShift(ctx, tx, sender.BranchID, sender.Actor.ID, request); err != nil {
			if errors.Is(err, models.ErrReferenceNotFound) {
				return "", helper.Invalid("cash_drawer_id", "Cash drawer not found.")
			}
			return "", syncError(ctx, ctxt, "ErrCreateShift", err)
		}
	}
	changed, err := q.syncRepository.ReplaceExpenses(ctx, tx, sender.BranchID, request, sender.At)
	if err != nil {
		return "", syncError(ctx, ctxt, "ErrReplaceExpenses", err)
	}
	if request.ClosedAt != nil {
		if err = q.syncRepository.CloseShift(ctx, tx, request); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCloseShift")
			return "", err
		}
	}
	if exists && !changed && request.ClosedAt == nil {
		return models.SyncStatusDuplicate, nil
	}
	return models.SyncStatusCreated, nil
}

// checkShift checks the cash of a shift made on a phone. The difference is judged by the expected cash the cashier
// saw: the sales of the shift may still be on their way, so the server cannot work it out yet.
func checkShift(request *models.SyncShift, now time.Time) error {
	v := &helper.Validation{}
	checkTime(v, "opened_at", request.OpenedAt, now)
	request.OpeningDenominations = checkDenominations(v, "opening_denominations", request.OpeningDenominations, request.OpeningCash)
	seen := map[uuid.UUID]bool{}
	for i, item := range request.Expenses {
		row := &helper.Validation{}
		if item != nil {
			checkExpense(row, item.Amount, item.Description)
			checkTime(row, "created_at", item.CreatedAt, now)
			item.Description = strings.TrimSpace(item.Description)
		}
		if item == nil || item.ID == uuid.Nil() || seen[item.ID] || len(row.Fields) > 0 {
			v.Add("expenses", "Row {row}: an expense needs an id, a time, an amount above 0 and a description.", "row", i+1)
			break
		}
		seen[item.ID] = true
	}
	if request.ClosedAt != nil {
		checkTime(v, "closed_at", *request.ClosedAt, now)
		request.ClosingDenominations = checkDenominations(v, "closing_denominations", request.ClosingDenominations, request.ActualCash)
		needsReason(v, request.ActualCash, request.ExpectedCash, request.DifferenceReason)
		request.DifferenceReason = strings.TrimSpace(request.DifferenceReason)
	}
	return v.Err()
}

// syncError names an id that already belongs to a record of another branch; other errors are logged.
func syncError(ctx context.Context, ctxt, scope string, err error) error {
	if errors.Is(err, models.ErrSyncConflict) {
		return helper.Conflict("This record already exists.")
	}
	helper.Log(ctx, slog.LevelError, err.Error(), ctxt, scope)
	return err
}

// knowShift makes sure the shift of a sale or a refund has arrived.
func (q *syncService) knowShift(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, shiftID uuid.UUID) error {
	ctxt := "SyncService-knowShift"
	known, err := q.syncRepository.RecordExists(ctx, tx, models.SyncKindShift, sender.BranchID, shiftID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrRecordExists")
		return err
	}
	if !known {
		return helper.Invalid("shift_id", "Shift not found.")
	}
	return nil
}

// syncTolerance absorbs the rounding of amounts worked out on a phone.
const syncTolerance = 1.0

// checkSale makes sure the amounts of a sale add up and returns its subtotal and fees.
func checkSale(request *models.SyncSale, now time.Time) (subtotal, feeTotal float64, err error) {
	v := &helper.Validation{}
	checkTime(v, "created_at", request.CreatedAt, now)
	if strings.TrimSpace(request.ReceiptNumber) == "" {
		v.Add("receipt_number", "Required")
	}
	if !slices.Contains(models.SalePaymentMethods, request.PaymentMethod) {
		v.Add("payment_method", "Choose a payment method.")
	}
	if len(request.Items) == 0 {
		v.Add("items", "Add at least one item.")
	}
	for i, item := range request.Items {
		if item == nil || item.Quantity <= 0 {
			v.Add("items", "Row {row}: quantity must be more than 0.", "row", i+1)
			continue
		}
		gross := item.Quantity * item.UnitPrice
		if item.UnitPrice < 0 || item.DiscountAmount < 0 || item.DiscountAmount > gross+syncTolerance {
			v.Add("items", "Row {row}: the price or the discount is invalid.", "row", i+1)
			continue
		}
		subtotal += round2(gross - item.DiscountAmount)
	}
	for _, fee := range request.Fees {
		if fee == nil || fee.Amount < 0 {
			v.Add("fees", "A fee cannot be negative.")
			continue
		}
		feeTotal += fee.Amount
	}
	subtotal, feeTotal = round2(subtotal), round2(feeTotal)
	if request.DiscountTotal < 0 || request.DiscountTotal > subtotal+syncTolerance {
		v.Add("discount_total", "The discount is more than the sale.")
	}
	if request.ServiceCharge < 0 || request.TaxTotal < 0 || request.TaxRate < 0 {
		v.Add("grand_total", "The amounts of this sale do not add up.")
	}
	if err = v.Err(); err != nil {
		return
	}
	total := subtotal - request.DiscountTotal + request.ServiceCharge + feeTotal + request.Rounding
	if !request.TaxIsInclusive {
		total += request.TaxTotal
	}
	if math.Abs(total-request.GrandTotal) > syncTolerance {
		return 0, 0, helper.Invalid("grand_total", "The amounts of this sale do not add up.")
	}
	if request.PaidAmount < request.GrandTotal-syncTolerance {
		err = helper.Invalid("paid_amount", "The amount paid is less than the total.")
	}
	return
}

func (q *syncService) SaveSale(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncSale) (string, error) {
	ctxt := "SyncService-SaveSale"
	exists, err := q.begin(ctx, tx, sender, models.SyncKindSale, request.ID)
	if err != nil {
		return "", err
	}
	if exists {
		return models.SyncStatusDuplicate, nil
	}
	subtotal, feeTotal, err := checkSale(request, sender.At)
	if err != nil {
		return "", err
	}
	record := &models.SaleRecord{BranchID: sender.BranchID, ShiftID: request.ShiftID, TaxID: request.TaxID, TaxRate: request.TaxRate}
	if request.ShiftID != nil {
		if err = q.knowShift(ctx, tx, sender, *request.ShiftID); err != nil {
			return "", err
		}
	}
	if request.TaxID != nil {
		// the tax may be gone by now; its name and rate stay on the sale
		if _, err = q.saleRepository.FindSaleTax(ctx, tx, sender.BranchID, *request.TaxID); errors.Is(err, models.ErrTaxNotFound) {
			record.TaxID = nil
		} else if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindSaleTax")
			return "", err
		}
	}
	var (
		products = make([]*models.SaleProduct, len(request.Items))
		items    = make([]*models.SaleItemRecord, len(request.Items))
		left     = map[uuid.UUID]float64{}
		short    []string
	)
	for i, item := range request.Items {
		product, err := q.saleRepository.LockSoldProduct(ctx, tx, sender.BranchID, item.ProductID)
		if err != nil {
			if errors.Is(err, models.ErrProductNotFound) {
				return "", helper.Invalid("items", "Product {id} not found.", "id", item.ProductID.String())
			}
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockSoldProduct")
			return "", err
		}
		cost, err := unitCostOf(ctx, tx, q.saleRepository, sender.BranchID, product, item.Quantity, item.VariantName)
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUnitCostOf")
			return "", err
		}
		name := item.ProductName
		if name == "" {
			name = product.Name
		}
		products[i] = product
		items[i] = &models.SaleItemRecord{
			SaleItem: models.SaleItem{
				ProductID:      &product.ID,
				ProductName:    name,
				VariantName:    optional(item.VariantName),
				Quantity:       item.Quantity,
				UnitPrice:      item.UnitPrice,
				DiscountAmount: item.DiscountAmount,
				Subtotal:       round2(item.Quantity*item.UnitPrice - item.DiscountAmount),
			},
			CategoryID: product.CategoryID,
			UnitCost:   cost,
		}
		record.CostTotal += round2(cost * item.Quantity)
		if product.TrackStock && len(product.Ingredients) == 0 {
			if _, seen := left[product.ID]; !seen {
				left[product.ID] = product.Stock
			}
			before := left[product.ID]
			left[product.ID] -= item.Quantity
			if before >= 0 && left[product.ID] < 0 {
				short = append(short, product.Name)
			}
		}
	}
	net := subtotal - request.DiscountTotal
	record.ID, record.ReceiptNumber, record.CreatedAt = request.ID, strings.TrimSpace(request.ReceiptNumber), request.CreatedAt
	record.CashierID, record.CashierName = &sender.Actor.ID, sender.Actor.Name
	record.PaymentMethod, record.TaxName, record.TaxTotal = request.PaymentMethod, optional(request.TaxName), request.TaxTotal
	record.Subtotal, record.DiscountTotal, record.ServiceCharge = subtotal, request.DiscountTotal, request.ServiceCharge
	record.FeeTotal, record.Rounding, record.GrandTotal, record.PaidAmount = feeTotal, request.Rounding, request.GrandTotal, request.GrandTotal
	record.ChangeAmount = round2(math.Max(request.PaidAmount-request.GrandTotal, 0))
	record.CostTotal = round2(record.CostTotal)
	record.Profit = new(round2(net - record.CostTotal))
	record.Label, record.Note = optional(request.Label), optional(request.Note)
	if record.MDRRate, record.MDRAmount, err = mdrOf(ctx, tx, q.saleRepository, sender.BranchID, request.PaymentMethod, request.GrandTotal); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMDROf")
		return "", err
	}
	if err = q.saleRepository.CreateSale(ctx, tx, record); err != nil {
		if errors.Is(err, models.ErrSaleConflict) {
			return "", helper.Conflict("A sale with this receipt number already exists.")
		}
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSale")
		return "", err
	}
	for i, item := range items {
		item.SaleID = record.ID
		if err = q.saleRepository.CreateSaleItem(ctx, tx, item); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSaleItem")
			return "", err
		}
		if err = moveProductStock(ctx, tx, q.stockRepository, products[i], &models.StockChange{
			BranchID:   sender.BranchID,
			Change:     -item.Quantity,
			Type:       models.StockMovementTypeSale,
			Reference:  record.ReceiptNumber,
			Actor:      sender.Actor,
			At:         request.CreatedAt,
			ReceivedAt: sender.At,
		}); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrMoveProductStock")
			return "", err
		}
	}
	for _, fee := range request.Fees {
		if err = q.saleRepository.CreateSaleFee(ctx, tx, record.ID, fee); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateSaleFee")
			return "", err
		}
	}
	if len(short) > 0 {
		if err = q.notificationRepository.CreateNotification(ctx, tx, models.NewNotification(sender.StoreID, &sender.BranchID, i18n.Tr("Stock below zero"),
			i18n.Tr("Sale {number} was made offline and sold more than the stock of: {products}. Count these products.", "number", record.ReceiptNumber, "products", strings.Join(short, ", ")),
			"stock", sender.At)); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateNotification")
			return "", err
		}
	}
	return models.SyncStatusCreated, nil
}

func (q *syncService) SaveReturn(ctx context.Context, tx pgx.Tx, sender *models.SyncContext, request *models.SyncReturn) (string, error) {
	exists, err := q.begin(ctx, tx, sender, models.SyncKindReturn, request.ID)
	if err != nil {
		return "", err
	}
	if exists {
		return models.SyncStatusDuplicate, nil
	}
	v := &helper.Validation{}
	checkTime(v, "created_at", request.CreatedAt, sender.At)
	if err = v.Err(); err != nil {
		return "", err
	}
	if request.ShiftID != nil {
		if err = q.knowShift(ctx, tx, sender, *request.ShiftID); err != nil {
			return "", err
		}
	}
	method := request.RefundMethod
	if method == "" {
		method = models.RefundMethodCash
	}
	if _, err = q.returnService.CreateReturn(ctx, tx, &models.ReturnCreate{
		ReturnRequest: &models.ReturnRequest{RefundMethod: method, Reason: request.Reason, ShiftID: request.ShiftID, Items: request.Items},
		ID:            &request.ID,
		BranchID:      sender.BranchID,
		DocumentID:    request.SaleID,
		Kind:          models.ReturnKindSale,
		Actor:         sender.Actor,
		At:            request.CreatedAt,
		ReceivedAt:    sender.At,
	}); err != nil {
		if errors.Is(err, models.ErrSaleNotFound) {
			return "", helper.Invalid("sale_id", "Sale not found.")
		}
		return "", err
	}
	return models.SyncStatusCreated, nil
}
