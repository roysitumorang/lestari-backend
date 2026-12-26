package repositories

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/pools"
)

// StoreRepository changes what belongs to the store as a whole: its name, storage and data.
type StoreRepository interface {
	FindStoreName(ctx context.Context, storeID uuid.UUID) (string, error)
	CreateStore(ctx context.Context, tx pgx.Tx, name string, createdAt time.Time) (uuid.UUID, error)
	CreateHeadOffice(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name, phone, email string, createdAt time.Time) (uuid.UUID, error)
	// CreateAccount creates a user of a branch; an email in use is ErrEmailTaken.
	CreateAccount(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, name, email, passwordHash, phone, role string, createdAt time.Time) (uuid.UUID, error)
	// SeedBranch gives a new branch its default payment methods, a cash drawer and every product of the store at
	// the prices of the head office, without stock.
	SeedBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, createdAt time.Time) error
	// ResetData deletes the chosen kinds of data of a branch and returns how many rows went, by kind.
	ResetData(ctx context.Context, tx pgx.Tx, request *models.DataReset) (map[string]int64, error)
}

type storeRepository struct {
	base
}

func NewStoreRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) StoreRepository {
	return &storeRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

func (q *storeRepository) FindStoreName(ctx context.Context, storeID uuid.UUID) (string, error) {
	ctxt := "StoreRepository-FindStoreName"
	return queryValue[string](ctx, q.dbRead, ctxt, "SELECT t.name FROM stores t WHERE t.id = $1", storeID)
}

// resetStatements are the statements that delete one kind of data; the shared lists go for the
// whole store, the rest for one branch. $1 is the branch, $2 and $3 bound the dated
// kinds, $4 is the time of the reset: what was added after it stays, also when the job runs
// later.
var resetStatements = map[string][]string{
	"images":   {"UPDATE products SET image_url = NULL, updated_at = $4 WHERE store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1) AND image_url IS NOT NULL"},
	"products": {"UPDATE products SET deleted_at = $4, updated_at = $4 WHERE store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1) AND deleted_at IS NULL AND created_at <= $4"},
	"sales": {
		"DELETE FROM returns WHERE branch_id = $1 AND kind = 'sale' AND created_at::date BETWEEN $2::date AND $3::date AND created_at <= $4",
		"DELETE FROM sales WHERE branch_id = $1 AND created_at::date BETWEEN $2::date AND $3::date AND created_at <= $4",
	},
	"purchases": {
		"DELETE FROM returns WHERE branch_id = $1 AND kind = 'purchase' AND created_at::date BETWEEN $2::date AND $3::date AND created_at <= $4",
		"DELETE FROM purchases WHERE branch_id = $1 AND purchase_date BETWEEN $2::date AND $3::date AND created_at <= $4",
	},
	"staff":      {"UPDATE users SET deleted_at = $4 WHERE branch_id = $1 AND role <> 'owner' AND deleted_at IS NULL AND created_at <= $4"},
	"taxes":      {"DELETE FROM taxes WHERE store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1) AND created_at <= $4"},
	"discounts":  {"DELETE FROM discounts WHERE store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1) AND created_at <= $4"},
	"categories": {"DELETE FROM categories WHERE store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1) AND created_at <= $4"},
	"fees":       {"DELETE FROM fees WHERE branch_id = $1 AND created_at <= $4"},
	"shifts":     {"DELETE FROM shifts WHERE branch_id = $1 AND opened_at::date BETWEEN $2::date AND $3::date AND opened_at <= $4"},
	// held bills live in the cashier app
	"held_transactions": {},
}

func (q *storeRepository) ResetData(ctx context.Context, tx pgx.Tx, request *models.DataReset) (map[string]int64, error) {
	ctxt := "StoreRepository-ResetData"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	response := map[string]int64{}
	for _, dataType := range request.DataTypes {
		for _, statement := range resetStatements[dataType] {
			// every statement gets the four parameters; the casts keep the unused ones typed
			sb.Reset()
			_, _ = sb.WriteString("WITH params AS (SELECT $1::uuid, $2::date, $3::date, $4::timestamptz) ")
			_, _ = sb.WriteString(statement)
			deleted, err := execute(ctx, tx, ctxt, sb.String(), request.BranchID, request.StartDate, request.EndDate, request.At)
			if err != nil {
				return nil, err
			}
			response[dataType] += deleted
		}
	}
	return response, nil
}

func (q *storeRepository) CreateStore(ctx context.Context, tx pgx.Tx, name string, createdAt time.Time) (uuid.UUID, error) {
	ctxt := "StoreRepository-CreateStore"
	return queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO stores (
		name
		, created_at
		, updated_at
	) VALUES ($1, $2, $2)
	RETURNING id`, name, createdAt)
}

func (q *storeRepository) CreateHeadOffice(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name, phone, email string, createdAt time.Time) (uuid.UUID, error) {
	ctxt := "StoreRepository-CreateHeadOffice"
	return queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO branches (
		store_id
		, name
		, code
		, is_head_office
		, phone
		, email
		, created_at
		, updated_at
	) VALUES ($1, $2, 'HQ', TRUE, $3, $4, $5, $5)
	RETURNING id`, storeID, name, phone, email, createdAt)
}

func (q *storeRepository) CreateAccount(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, name, email, passwordHash, phone, role string, createdAt time.Time) (uuid.UUID, error) {
	ctxt := "StoreRepository-CreateAccount"
	response, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO users (
		store_id
		, branch_id
		, name
		, email
		, password_hash
		, phone
		, role
		, notifications
		, created_at
		, updated_at
	) VALUES ($1, $2, $3, LOWER($4), $5, NULLIF($6, ''), $7, $8::jsonb, $9, $9)
	RETURNING id`, storeID, branchID, name, email, passwordHash, phone, role, models.DefaultNotifications, createdAt)
	if IsUniqueViolation(err) {
		return response, models.ErrEmailTaken
	}
	return response, err
}

func (q *storeRepository) SeedBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, createdAt time.Time) error {
	ctxt := "StoreRepository-SeedBranch"
	if _, err := execute(ctx, tx, ctxt, `INSERT INTO payment_methods (branch_id, name, type, created_at, updated_at) VALUES
		($1, 'Cash', 'cash', $2, $2)
		, ($1, 'Debit card', 'debit', $2, $2)
		, ($1, 'QRIS', 'qris', $2, $2)
		, ($1, 'Bank transfer', 'bank_transfer', $2, $2)`, branchID, createdAt); err != nil {
		return err
	}
	if _, err := execute(ctx, tx, ctxt, "INSERT INTO cash_drawers (branch_id, name, created_at, updated_at) VALUES ($1, 'Main drawer', $2, $2)", branchID, createdAt); err != nil {
		return err
	}
	_, err := execute(ctx, tx, ctxt, `INSERT INTO branch_products (
		branch_id
		, product_id
		, selling_price
		, purchase_price
		, price_type
		, discount_type
		, discount_value
		, wholesale_prices
		, units
		, variants
		, minimum_stock
		, is_available
		, created_at
		, updated_at
	)
	SELECT b.id
		, hq.product_id
		, hq.selling_price
		, hq.purchase_price
		, hq.price_type
		, hq.discount_type
		, hq.discount_value
		, hq.wholesale_prices
		, hq.units
		, hq.variants
		, hq.minimum_stock
		, hq.is_available
		, $2
		, $2
	FROM branches b
	JOIN branches h ON h.store_id = b.store_id AND h.is_head_office AND h.id <> b.id
	JOIN branch_products hq ON hq.branch_id = h.id
	WHERE b.id = $1`, branchID, createdAt)
	return err
}
