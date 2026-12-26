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
	// CloseShift closes an open shift and tells whether there was one.
	CloseShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift) (bool, error)
	CreateFinanceEntry(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, entryDate string, request *models.SyncFinanceEntry, receivedAt time.Time) error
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
	models.SyncKindShift:        "shifts",
	models.SyncKindFinanceEntry: "finance_entries",
	models.SyncKindSale:         "sales",
	models.SyncKindReturn:       "returns",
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
	)
	SELECT $1
		, d.branch_id
		, d.id
		, $4
		, $5
		, $6
	FROM cash_drawers d
	WHERE d.id = $3
		AND d.branch_id = $2`, request.ID, branchID, request.CashDrawerID, nullID(cashierID), request.OpenedAt, request.OpeningCash)
	if IsUniqueViolation(err) {
		return models.ErrSyncConflict
	}
	if err == nil && created == 0 {
		return models.ErrReferenceNotFound
	}
	return err
}

func (q *syncRepository) CloseShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.SyncShift) (bool, error) {
	ctxt := "SyncRepository-CloseShift"
	closed, err := execute(ctx, tx, ctxt, `UPDATE shifts SET
		closed_at = $3
		, actual_cash = $4
		, cash_in = $5
		, cash_out = $6
	WHERE id = $1
		AND branch_id = $2
		AND closed_at IS NULL`, request.ID, branchID, request.ClosedAt, request.ActualCash, request.CashIn, request.CashOut)
	return closed > 0, err
}

func (q *syncRepository) CreateFinanceEntry(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, entryDate string, request *models.SyncFinanceEntry, receivedAt time.Time) error {
	ctxt := "SyncRepository-CreateFinanceEntry"
	_, err := execute(ctx, tx, ctxt, `INSERT INTO finance_entries (
		id
		, branch_id
		, entry_date
		, type
		, category
		, amount
		, payment_method
		, cash_drawer_id
		, description
		, created_at
		, updated_at
	) VALUES ($1, $2, $3::date, $4, $5, $6, $7, (SELECT d.id FROM cash_drawers d WHERE d.id = $8 AND d.branch_id = $2), NULLIF($9, ''), $10, $11)`,
		request.ID, branchID, entryDate, request.Type, request.Category, request.Amount, request.PaymentMethod, request.CashDrawerID,
		request.Description, request.CreatedAt, receivedAt)
	if IsUniqueViolation(err) {
		return errors.Join(models.ErrSyncConflict, err)
	}
	return err
}
