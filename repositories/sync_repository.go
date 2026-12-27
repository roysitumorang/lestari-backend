package repositories

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

// SyncRepository reads what a phone keeps to sell offline and stores what it recorded.
type SyncRepository interface {
	// FindProducts lists the products of a branch changed at or after since (all with the zero time), without
	// their cost.
	FindProducts(ctx context.Context, branchID uuid.UUID, since time.Time) ([]*models.SyncProduct, error)
	// FindDeletedProductIDs lists the products of the store deleted at or after since.
	FindDeletedProductIDs(ctx context.Context, storeID uuid.UUID, since time.Time) ([]uuid.UUID, error)
	FindCategories(ctx context.Context, storeID uuid.UUID) ([]*models.SyncCategory, error)
	FindTaxes(ctx context.Context, storeID uuid.UUID) ([]*models.SyncTax, error)
	FindDiscounts(ctx context.Context, storeID uuid.UUID) ([]*models.SyncDiscount, error)
	FindFees(ctx context.Context, branchID uuid.UUID) ([]*models.SyncFee, error)
	FindPaymentMethods(ctx context.Context, branchID uuid.UUID) ([]*models.SyncPaymentMethod, error)
	FindCashDrawers(ctx context.Context, branchID uuid.UUID) ([]*models.SyncCashDrawer, error)
	// LockRecord makes requests that carry the same record wait for each other until the transaction ends.
	LockRecord(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
	// RecordExists tells whether a record of a kind (models.SyncKind…) with this id is already in the branch.
	RecordExists(ctx context.Context, tx pgx.Tx, kind string, branchID, id uuid.UUID) (bool, error)
	CreateShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift, receivedAt time.Time) error
	// LockOpenShift locks a shift until the transaction ends and tells whether it is still open.
	LockOpenShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (bool, error)
	// ReplaceExpenses makes the expenses of a shift those of the request and tells whether that changed anything.
	ReplaceExpenses(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift, receivedAt time.Time) (bool, error)
	CloseShift(ctx context.Context, tx pgx.Tx, request *models.SyncShift, receivedAt time.Time) error
}

type syncRepository struct {
	base
}

func NewSyncRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) SyncRepository {
	return &syncRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

func (q *syncRepository) FindProducts(ctx context.Context, branchID uuid.UUID, since time.Time) ([]*models.SyncProduct, error) {
	ctxt := "SyncRepository-FindProducts"
	// the write pool: a phone downloads right after it uploaded, and must see the stock its sales left
	return queryRows[models.SyncProduct](ctx, q.dbWrite, ctxt, `SELECT t.id
		, t.parent_id
		, t.variant_name
		, t.has_variants
		, t.name
		, t.item_type
		, t.sku
		, t.barcode
		, t.category_id
		, t.unit
		, t.selling_price
		, t.price_type
		, t.tax_id
		, t.discount_type
		, t.discount_value
		, t.wholesale_prices
		-- a recipe has no stock of its own
		, t.track_stock AND t.ingredients = '[]' AS track_stock
		, t.stock
		, t.minimum_stock
		, t.image_url
		, t.is_available
		, t.updated_at
	FROM product_details t
	WHERE t.branch_id = $1
		AND t.deleted_at IS NULL
		AND t.updated_at >= $2
	ORDER BY t.id`, branchID, since)
}

func (q *syncRepository) FindDeletedProductIDs(ctx context.Context, storeID uuid.UUID, since time.Time) ([]uuid.UUID, error) {
	ctxt := "SyncRepository-FindDeletedProductIDs"
	response, err := queryValue[[]uuid.UUID](ctx, q.dbWrite, ctxt, `SELECT COALESCE(ARRAY_AGG(t.id ORDER BY t.id), '{}')
	FROM products t
	WHERE t.store_id = $1
		AND t.deleted_at >= $2`, storeID, since)
	return response, err
}

func (q *syncRepository) FindCategories(ctx context.Context, storeID uuid.UUID) ([]*models.SyncCategory, error) {
	ctxt := "SyncRepository-FindCategories"
	return queryRows[models.SyncCategory](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.color, t.sort_order FROM categories t WHERE t.store_id = $1 AND t.deleted_at IS NULL ORDER BY t.sort_order NULLS LAST, t.name", storeID)
}

func (q *syncRepository) FindTaxes(ctx context.Context, storeID uuid.UUID) ([]*models.SyncTax, error) {
	ctxt := "SyncRepository-FindTaxes"
	return queryRows[models.SyncTax](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.rate, t.is_inclusive FROM taxes t WHERE t.store_id = $1 AND t.deleted_at IS NULL ORDER BY t.name", storeID)
}

func (q *syncRepository) FindDiscounts(ctx context.Context, storeID uuid.UUID) ([]*models.SyncDiscount, error) {
	ctxt := "SyncRepository-FindDiscounts"
	return queryRows[models.SyncDiscount](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.type, t.value FROM discounts t WHERE t.store_id = $1 AND t.deleted_at IS NULL ORDER BY t.name", storeID)
}

func (q *syncRepository) FindFees(ctx context.Context, branchID uuid.UUID) ([]*models.SyncFee, error) {
	ctxt := "SyncRepository-FindFees"
	return queryRows[models.SyncFee](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.amount_type, t.amount FROM fees t WHERE t.branch_id = $1 AND t.deleted_at IS NULL ORDER BY t.name", branchID)
}

func (q *syncRepository) FindPaymentMethods(ctx context.Context, branchID uuid.UUID) ([]*models.SyncPaymentMethod, error) {
	ctxt := "SyncRepository-FindPaymentMethods"
	return queryRows[models.SyncPaymentMethod](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.type FROM payment_methods t WHERE t.branch_id = $1 AND t.is_active AND t.deleted_at IS NULL ORDER BY t.id", branchID)
}

func (q *syncRepository) FindCashDrawers(ctx context.Context, branchID uuid.UUID) ([]*models.SyncCashDrawer, error) {
	ctxt := "SyncRepository-FindCashDrawers"
	return queryRows[models.SyncCashDrawer](ctx, q.dbRead, ctxt, "SELECT t.id, t.name FROM cash_drawers t WHERE t.branch_id = $1 AND t.deleted_at IS NULL ORDER BY t.id", branchID)
}

func (q *syncRepository) LockRecord(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	ctxt := "SyncRepository-LockRecord"
	_, err := execute(ctx, tx, ctxt, "SELECT PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1::text, 0))", id.String())
	return err
}

// syncTables maps the kinds of records to their tables.
var syncTables = map[string]string{
	models.SyncKindShift:  "shifts",
	models.SyncKindSale:   "sales",
	models.SyncKindReturn: "returns",
}

func (q *syncRepository) RecordExists(ctx context.Context, tx pgx.Tx, kind string, branchID, id uuid.UUID) (bool, error) {
	ctxt := "SyncRepository-RecordExists"
	return queryValue[bool](ctx, tx, ctxt, sprintf("SELECT EXISTS(SELECT 1 FROM %s t WHERE t.id = $1 AND t.branch_id = $2)", syncTables[kind]), id, branchID)
}

func (q *syncRepository) CreateShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift, receivedAt time.Time) error {
	ctxt := "SyncRepository-CreateShift"
	created, err := execute(ctx, tx, ctxt, `INSERT INTO shifts (
		id
		, branch_id
		, cash_drawer_id
		, created_by
		, opened_at
		, opening_cash
		, opening_denominations
		, created_at
		, updated_by
		, updated_at
	)
	SELECT $1
		, d.branch_id
		, d.id
		, $4
		, $5
		, $6
		, $7
		, $8
		, $4
		, $8
	FROM cash_drawers d
	WHERE d.id = $3
		AND d.branch_id = $2`, request.ID, branchID, request.CashDrawerID, by(ctx), request.OpenedAt, request.OpeningCash, request.OpeningDenominations, receivedAt)
	if IsUniqueViolation(err) {
		return models.ErrSyncConflict
	}
	if err == nil && created == 0 {
		return models.ErrReferenceNotFound
	}
	if err != nil {
		return err
	}
	return auditNew(ctx, tx, ctxt, "shifts", receivedAt, request.ID)
}

func (q *syncRepository) LockOpenShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (bool, error) {
	err := lockShift(ctx, tx, "SyncRepository-LockOpenShift", "UPDATE", branchID, shiftID)
	if errors.Is(err, models.ErrShiftClosed) {
		return false, nil
	}
	return err == nil, err
}

func (q *syncRepository) ReplaceExpenses(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift, receivedAt time.Time) (bool, error) {
	ctxt := "SyncRepository-ReplaceExpenses"
	ids := make([]uuid.UUID, len(request.Expenses))
	for i, item := range request.Expenses {
		ids[i] = item.ID
	}
	changed, err := deleteRows(ctx, tx, ctxt, "finance_entries", "WHERE t.shift_id = $1 AND t.id <> ALL($2) AND t.deleted_at IS NULL", []any{request.ID, ids},
		&models.Deletion{At: receivedAt, Reason: models.ExpenseRemovedOffline})
	if err != nil {
		return false, err
	}
	for _, item := range request.Expenses {
		rowsAffected, err := execute(ctx, tx, ctxt, `INSERT INTO finance_entries (
			id
			, branch_id
			, shift_id
			, cash_drawer_id
			, entry_date
			, spent_at
			, type
			, category
			, amount
			, payment_method
			, description
			, created_by
			, created_at
			, updated_by
			, updated_at
		) VALUES ($1, $2, $3, $4, $5::date, $9, 'expense', $6, $7, 'cash', $8, $10, $11, $10, $11)
		ON CONFLICT (id) DO NOTHING`,
			item.ID, branchID, request.ID, request.CashDrawerID, item.SpentAt.In(helperLocation()).Format(time.DateOnly), models.ShiftExpenseCategory,
			item.Amount, item.Description, item.SpentAt, by(ctx), receivedAt)
		if err != nil {
			return false, err
		}
		if rowsAffected > 0 {
			if err = auditNew(ctx, tx, ctxt, "finance_entries", receivedAt, item.ID); err != nil {
				return false, err
			}
			changed++
			continue
		}
		// it is stored already: only what the cashier changed since then, and only in this shift
		if err = audit(ctx, tx, ctxt, auditUpdated, "finance_entries", "", receivedAt, func() (err error) {
			rowsAffected, err = execute(ctx, tx, ctxt, `UPDATE finance_entries SET
				amount = $3
				, description = $4
				, updated_at = $5
				, updated_by = $6
			WHERE id = $1
				AND shift_id = $2
				AND deleted_at IS NULL
				AND (amount, description) IS DISTINCT FROM ($3, $4)`, item.ID, request.ID, item.Amount, item.Description, receivedAt, by(ctx))
			return
		}, item.ID); err != nil {
			return false, err
		}
		changed += rowsAffected
	}
	stored, err := queryValue[int](ctx, tx, ctxt, "SELECT COUNT(1) FROM finance_entries t WHERE t.shift_id = $1 AND t.deleted_at IS NULL", request.ID)
	if err == nil && stored != len(request.Expenses) {
		err = models.ErrSyncConflict
	}
	return changed > 0, err
}

func (q *syncRepository) CloseShift(ctx context.Context, tx pgx.Tx, request *models.SyncShift, receivedAt time.Time) error {
	return closeShift(ctx, tx, "SyncRepository-CloseShift", request.ID, *request.ClosedAt, receivedAt, request.ActualCash, request.ClosingDenominations, request.DifferenceReason)
}
