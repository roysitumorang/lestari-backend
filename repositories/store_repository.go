package repositories

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

// StoreRepository changes what belongs to the store as a whole: its name, storage and data.
type StoreRepository interface {
	FindStoreName(ctx context.Context, storeID uuid.UUID) (string, error)
	CreateStore(ctx context.Context, tx pgx.Tx, name string, createdAt time.Time) (uuid.UUID, error)
	CreateHeadOffice(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, name, phone, email string, createdAt time.Time) (uuid.UUID, error)
	// CreateAccount creates the owner of a new store, who is also the writer of the context; an email in use is ErrEmailTaken.
	CreateAccount(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, name, email, passwordHash, phone, role string, createdAt time.Time) (uuid.UUID, error)
	// SeedBranch gives a new branch its default payment methods, a cash drawer and every product of the store at
	// the prices of the head office, without stock.
	SeedBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, createdAt time.Time) error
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

func (q *storeRepository) CreateStore(ctx context.Context, tx pgx.Tx, name string, createdAt time.Time) (uuid.UUID, error) {
	ctxt := "StoreRepository-CreateStore"
	return queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO stores (
		name
		, created_at
		, updated_at
		, created_by
		, updated_by
	) VALUES ($1, $2, $2, $3, $3)
	RETURNING id`, name, createdAt, by(ctx))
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
		, created_by
		, updated_by
	) VALUES ($1, $2, 'HQ', TRUE, $3, $4, $5, $5, $6, $6)
	RETURNING id`, storeID, name, phone, email, createdAt, by(ctx))
}

func (q *storeRepository) CreateAccount(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, name, email, passwordHash, phone, role string, createdAt time.Time) (uuid.UUID, error) {
	ctxt := "StoreRepository-CreateAccount"
	response, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO users (
		id
		, store_id
		, branch_id
		, name
		, email
		, password_hash
		, phone
		, role
		, notifications
		, created_at
		, updated_at
		, created_by
		, updated_by
	) VALUES ($10, $1, $2, $3, LOWER($4), $5, NULLIF($6, ''), $7, $8::jsonb, $9, $9, $10, $10)
	RETURNING id`, storeID, branchID, name, email, passwordHash, phone, role, models.DefaultNotifications, createdAt, by(ctx))
	if IsUniqueViolation(err) {
		return response, models.ErrEmailTaken
	}
	return response, err
}

func (q *storeRepository) SeedBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, createdAt time.Time) error {
	ctxt := "StoreRepository-SeedBranch"
	if _, err := execute(ctx, tx, ctxt, `INSERT INTO payment_methods (branch_id, name, type, created_at, updated_at, created_by, updated_by) VALUES
		($1, 'Cash', 'cash', $2, $2, $3, $3)
		, ($1, 'Debit card', 'debit', $2, $2, $3, $3)
		, ($1, 'QRIS', 'qris', $2, $2, $3, $3)
		, ($1, 'Bank transfer', 'bank_transfer', $2, $2, $3, $3)`, branchID, createdAt, by(ctx)); err != nil {
		return err
	}
	if _, err := execute(ctx, tx, ctxt, "INSERT INTO cash_drawers (branch_id, name, created_at, updated_at, created_by, updated_by) VALUES ($1, 'Main drawer', $2, $2, $3, $3)", branchID, createdAt, by(ctx)); err != nil {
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
		, minimum_stock
		, is_available
		, created_at
		, updated_at
		, created_by
		, updated_by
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
		, hq.minimum_stock
		, hq.is_available
		, $2
		, $2
		, $3
		, $3
	FROM branches b
	JOIN branches h ON h.store_id = b.store_id AND h.is_head_office AND h.id <> b.id
	JOIN branch_products hq ON hq.branch_id = h.id
	WHERE b.id = $1`, branchID, createdAt, by(ctx))
	return err
}
