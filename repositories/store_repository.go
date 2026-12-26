package repositories

import (
	"context"
	"errors"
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
	FindStorage(ctx context.Context, storeID uuid.UUID) (*models.Storage, error)
	CreateStore(ctx context.Context, tx pgx.Tx, name string, createdAt time.Time) (uuid.UUID, error)
	CreateHeadOffice(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name, phone, email string, createdAt time.Time) (uuid.UUID, error)
	// CreateAccount creates a user of a branch; an email in use is ErrEmailTaken.
	CreateAccount(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, name, email, passwordHash, phone, role string, createdAt time.Time) (uuid.UUID, error)
	// SeedBranch gives a new branch its default payment methods and cash drawer.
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

func (q *storeRepository) FindStorage(ctx context.Context, storeID uuid.UUID) (*models.Storage, error) {
	ctxt := "StoreRepository-FindStorage"
	response, err := queryRow[models.Storage](ctx, q.dbRead, ctxt, `SELECT ROUND((
			(SELECT COALESCE(SUM(u.size), 0) FROM uploads u WHERE u.store_id = t.id) / 1048576.0
			+ (SELECT COUNT(1) FROM sales sa JOIN branches b ON b.id = sa.branch_id WHERE b.store_id = t.id) * 0.004
			+ (SELECT COUNT(1) FROM products pr JOIN branches b ON b.id = pr.branch_id WHERE b.store_id = t.id) * 0.002
		)::numeric, 2) AS used_mb
		, (SELECT COUNT(1) FROM sales sa JOIN branches b ON b.id = sa.branch_id WHERE b.store_id = t.id) AS transaction_count
	FROM stores t
	WHERE t.id = $1`, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return &models.Storage{}, nil
	}
	return response, err
}

// resetStatements are the statements that delete one kind of data. $1 is the branch, $2 and $3 bound the dated
// kinds, $4 is the time of the reset.
var resetStatements = map[string][]string{
	"images":   {"UPDATE products SET image_url = NULL WHERE branch_id = $1 AND image_url IS NOT NULL"},
	"products": {"UPDATE products SET deleted_at = $4 WHERE branch_id = $1 AND deleted_at IS NULL"},
	"sales": {
		"DELETE FROM returns WHERE branch_id = $1 AND kind = 'sale' AND created_at::date BETWEEN $2::date AND $3::date",
		"DELETE FROM sales WHERE branch_id = $1 AND created_at::date BETWEEN $2::date AND $3::date",
	},
	"purchases": {
		"DELETE FROM returns WHERE branch_id = $1 AND kind = 'purchase' AND created_at::date BETWEEN $2::date AND $3::date",
		"DELETE FROM purchases WHERE branch_id = $1 AND purchase_date BETWEEN $2::date AND $3::date",
	},
	"customers":  {"DELETE FROM customers WHERE branch_id = $1"},
	"suppliers":  {"DELETE FROM suppliers WHERE branch_id = $1"},
	"staff":      {"UPDATE users SET deleted_at = $4 WHERE branch_id = $1 AND role <> 'owner' AND deleted_at IS NULL"},
	"taxes":      {"DELETE FROM taxes WHERE branch_id = $1"},
	"discounts":  {"DELETE FROM discounts WHERE branch_id = $1"},
	"categories": {"DELETE FROM categories WHERE branch_id = $1"},
	"fees":       {"DELETE FROM fees WHERE branch_id = $1"},
	"promotions": {"DELETE FROM promotions WHERE branch_id = $1"},
	"shifts":     {"DELETE FROM shifts WHERE branch_id = $1 AND opened_at::date BETWEEN $2::date AND $3::date"},
	"points": {
		"DELETE FROM point_ledger WHERE customer_id IN (SELECT c.id FROM customers c WHERE c.branch_id = $1)",
		"UPDATE customers SET points = 0 WHERE branch_id = $1 AND points <> 0",
	},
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
	_, err := execute(ctx, tx, ctxt, "INSERT INTO cash_drawers (branch_id, name, created_at, updated_at) VALUES ($1, 'Main drawer', $2, $2)", branchID, createdAt)
	return err
}
