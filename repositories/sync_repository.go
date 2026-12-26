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
	CreateShift(ctx context.Context, tx pgx.Tx, branchID, cashierID uuid.UUID, request *models.SyncShift) error
	// LockOpenShift locks a shift until the transaction ends and tells whether it is still open.
	LockOpenShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (bool, error)
	// ReplaceExpenses makes the expenses of a shift those of the request and tells whether that changed anything.
	ReplaceExpenses(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift, receivedAt time.Time) (bool, error)
	CloseShift(ctx context.Context, tx pgx.Tx, request *models.SyncShift) error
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
		, COALESCE((
			SELECT JSONB_AGG(v.item - 'purchase_price' ORDER BY v.position)
			FROM JSONB_ARRAY_ELEMENTS(CASE JSONB_TYPEOF(t.variants) WHEN 'array' THEN t.variants ELSE '[]' END) WITH ORDINALITY v (item, position)
		), '[]') AS variants
		, t.track_stock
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
	return queryRows[models.SyncCategory](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.color, t.sort_order FROM categories t WHERE t.store_id = $1 ORDER BY t.sort_order NULLS LAST, t.name", storeID)
}

func (q *syncRepository) FindTaxes(ctx context.Context, storeID uuid.UUID) ([]*models.SyncTax, error) {
	ctxt := "SyncRepository-FindTaxes"
	return queryRows[models.SyncTax](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.rate, t.is_inclusive FROM taxes t WHERE t.store_id = $1 ORDER BY t.name", storeID)
}

func (q *syncRepository) FindDiscounts(ctx context.Context, storeID uuid.UUID) ([]*models.SyncDiscount, error) {
	ctxt := "SyncRepository-FindDiscounts"
	return queryRows[models.SyncDiscount](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.type, t.value FROM discounts t WHERE t.store_id = $1 ORDER BY t.name", storeID)
}

func (q *syncRepository) FindFees(ctx context.Context, branchID uuid.UUID) ([]*models.SyncFee, error) {
	ctxt := "SyncRepository-FindFees"
	return queryRows[models.SyncFee](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.amount_type, t.amount FROM fees t WHERE t.branch_id = $1 AND t.applies_to IN ('sale', 'both') ORDER BY t.name", branchID)
}

func (q *syncRepository) FindPaymentMethods(ctx context.Context, branchID uuid.UUID) ([]*models.SyncPaymentMethod, error) {
	ctxt := "SyncRepository-FindPaymentMethods"
	return queryRows[models.SyncPaymentMethod](ctx, q.dbRead, ctxt, "SELECT t.id, t.name, t.type FROM payment_methods t WHERE t.branch_id = $1 AND t.is_active ORDER BY t.id", branchID)
}

func (q *syncRepository) FindCashDrawers(ctx context.Context, branchID uuid.UUID) ([]*models.SyncCashDrawer, error) {
	ctxt := "SyncRepository-FindCashDrawers"
	return queryRows[models.SyncCashDrawer](ctx, q.dbRead, ctxt, "SELECT t.id, t.name FROM cash_drawers t WHERE t.branch_id = $1 ORDER BY t.id", branchID)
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

func (q *syncRepository) CreateShift(ctx context.Context, tx pgx.Tx, branchID, cashierID uuid.UUID, request *models.SyncShift) error {
	ctxt := "SyncRepository-CreateShift"
	created, err := execute(ctx, tx, ctxt, `INSERT INTO shifts (
		id
		, branch_id
		, cash_drawer_id
		, cashier_id
		, opened_at
		, opening_cash
		, opening_denominations
	)
	SELECT $1
		, d.branch_id
		, d.id
		, $4
		, $5
		, $6
		, $7
	FROM cash_drawers d
	WHERE d.id = $3
		AND d.branch_id = $2`, request.ID, branchID, request.CashDrawerID, nullID(cashierID), request.OpenedAt, request.OpeningCash, request.OpeningDenominations)
	if IsUniqueViolation(err) {
		return models.ErrSyncConflict
	}
	if err == nil && created == 0 {
		return models.ErrReferenceNotFound
	}
	return err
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
	changed, err := execute(ctx, tx, ctxt, "DELETE FROM finance_entries WHERE shift_id = $1 AND id <> ALL($2)", request.ID, ids)
	if err != nil {
		return false, err
	}
	for _, item := range request.Expenses {
		// the last WHERE skips an expense that is already stored like this, and one of another shift
		rowsAffected, err := execute(ctx, tx, ctxt, `INSERT INTO finance_entries (
			id
			, branch_id
			, shift_id
			, cash_drawer_id
			, entry_date
			, type
			, category
			, amount
			, payment_method
			, description
			, created_at
			, updated_at
		) VALUES ($1, $2, $3, $4, $5::date, 'expense', $6, $7, 'cash', $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			amount = EXCLUDED.amount
			, description = EXCLUDED.description
			, updated_at = EXCLUDED.updated_at
		WHERE finance_entries.shift_id = EXCLUDED.shift_id
			AND (finance_entries.amount, finance_entries.description) IS DISTINCT FROM (EXCLUDED.amount, EXCLUDED.description)`,
			item.ID, branchID, request.ID, request.CashDrawerID, item.CreatedAt.In(helperLocation()).Format(time.DateOnly), models.ShiftExpenseCategory,
			item.Amount, item.Description, item.CreatedAt, receivedAt)
		if err != nil {
			return false, err
		}
		changed += rowsAffected
	}
	stored, err := queryValue[int](ctx, tx, ctxt, "SELECT COUNT(1) FROM finance_entries t WHERE t.shift_id = $1", request.ID)
	if err == nil && stored != len(request.Expenses) {
		err = models.ErrSyncConflict
	}
	return changed > 0, err
}

func (q *syncRepository) CloseShift(ctx context.Context, tx pgx.Tx, request *models.SyncShift) error {
	ctxt := "SyncRepository-CloseShift"
	_, err := execute(ctx, tx, ctxt, `UPDATE shifts SET
		closed_at = $2
		, actual_cash = $3
		, closing_denominations = $4
		, difference_reason = NULLIF($5, '')
	WHERE id = $1`, request.ID, request.ClosedAt, request.ActualCash, request.ClosingDenominations, request.DifferenceReason)
	return err
}
