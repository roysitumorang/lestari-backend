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

type ReturnRepository interface {
	FindReturns(ctx context.Context, request *models.ReturnFilter) ([]*models.Return, int64, error)
	// FindReturn returns a return with its items.
	FindReturn(ctx context.Context, tx pgx.Tx, branchID, returnID uuid.UUID) (*models.Return, error)
	// FindReceiptNumber is the receipt number of the sale a return is made against.
	FindReceiptNumber(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (string, error)
	NextReturnNumber(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, at time.Time) (string, error)
	// CreateReturn stores the header of a return and returns its id.
	CreateReturn(ctx context.Context, tx pgx.Tx, request *models.ReturnCreate, returnNumber string) (uuid.UUID, error)
	CreateReturnItem(ctx context.Context, tx pgx.Tx, returnID uuid.UUID, request *models.ReturnItem) error
	SetRefundAmount(ctx context.Context, tx pgx.Tx, returnID uuid.UUID, amount float64, at time.Time) error
	// FindSaleLine totals a product on a sale: its quantity and average price after discounts.
	// A product that is not on the sale is pgx.ErrNoRows.
	FindSaleLine(ctx context.Context, tx pgx.Tx, saleID, productID uuid.UUID) (*models.SoldQuantity, error)
	// FindReturnedQuantity is how much of a product of a sale was already returned.
	FindReturnedQuantity(ctx context.Context, tx pgx.Tx, saleID, productID, exceptReturnID uuid.UUID) (float64, error)
}

type returnRepository struct {
	base
}

func NewReturnRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) ReturnRepository {
	return &returnRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

const (
	returnColumns = `t.id
		, t.returned_at
		, t.created_at
		, t.return_number
		, t.refund_method
		, t.refund_amount
		, t.reason
		, u.name AS cashier_name
		, (SELECT COUNT(1) FROM return_items ri WHERE ri.return_id = t.id) AS item_count
		, t.sale_id
		, sa.receipt_number`
	returnFrom = `
	FROM returns t
	JOIN users u ON u.id = t.created_by
	LEFT JOIN sales sa ON sa.id = t.sale_id `
)

var mapReturnSortExpressions = map[string]string{
	"returned_at": "t.returned_at", "created_at": "t.created_at", "return_number": "t.return_number", "refund_method": "t.refund_method", "refund_amount": "t.refund_amount",
	"cashier_name": "u.name", "item_count": "(SELECT COUNT(1) FROM return_items ri WHERE ri.return_id = t.id)",
}

func (q *returnRepository) FindReturns(ctx context.Context, request *models.ReturnFilter) ([]*models.Return, int64, error) {
	ctxt := "ReturnRepository-FindReturns"
	var cond conditions
	cond.add("t.branch_id = $%d", request.BranchID)
	cond.raw("t.deleted_at IS NULL")
	if request.Keyword != "" {
		cond.add("(t.return_number ILIKE $%d OR sa.receipt_number ILIKE $%d)", "%"+request.Keyword+"%")
	}
	if request.StartDate != "" {
		cond.add("t.returned_at::date >= $%d::date", request.StartDate)
	}
	if request.EndDate != "" {
		cond.add("t.returned_at::date <= $%d::date", request.EndDate)
	}
	where := cond.where()
	total, err := queryValue[int64](ctx, q.dbRead, ctxt, "SELECT COUNT(1)"+returnFrom+where, cond.params...)
	if err != nil || total == 0 {
		return []*models.Return{}, 0, err
	}
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString("SELECT ")
	_, _ = sb.WriteString(returnColumns)
	_, _ = sb.WriteString(returnFrom)
	_, _ = sb.WriteString(where)
	_, _ = sb.WriteString(orderBy(request.Sortings, mapReturnSortExpressions, "t.returned_at DESC, t.id DESC"))
	_, _ = sb.WriteString(paginate(request.Limit, request.Page))
	response, err := queryRows[models.Return](ctx, q.dbRead, ctxt, sb.String(), cond.params...)
	return response, total, err
}

func (q *returnRepository) FindReturn(ctx context.Context, tx pgx.Tx, branchID, returnID uuid.UUID) (*models.Return, error) {
	ctxt := "ReturnRepository-FindReturn"
	response, err := queryRow[models.Return](ctx, q.reader(tx), ctxt, "SELECT "+returnColumns+`
		, COALESCE((
			SELECT JSON_AGG(JSON_BUILD_OBJECT(
				'product_id', i.product_id
				, 'product_name', i.product_name
				, 'quantity', i.quantity
				, 'unit_price', i.unit_price
				, 'unit_cost', i.unit_price
				, 'subtotal', i.subtotal
			) ORDER BY i.id)
			FROM return_items i
			WHERE i.return_id = t.id
		), '[]') AS items`+returnFrom+`
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL`, returnID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrReturnNotFound
	}
	return response, err
}

func (q *returnRepository) FindReceiptNumber(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (string, error) {
	ctxt := "ReturnRepository-FindReceiptNumber"
	response, err := queryValue[string](ctx, q.reader(tx), ctxt, "SELECT t.receipt_number FROM sales t WHERE t.id = $1 AND t.branch_id = $2 AND t.deleted_at IS NULL", saleID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", models.ErrSaleNotFound
	}
	return response, err
}

func (q *returnRepository) NextReturnNumber(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, at time.Time) (string, error) {
	ctxt := "ReturnRepository-NextReturnNumber"
	return nextNumber(ctx, tx, ctxt, "RJ", at.In(helperLocation()).Format("20060102"), "returns", "return_number", "branch_id", branchID)
}

func (q *returnRepository) CreateReturn(ctx context.Context, tx pgx.Tx, request *models.ReturnCreate, returnNumber string) (uuid.UUID, error) {
	ctxt := "ReturnRepository-CreateReturn"
	return queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO returns (
		id
		, branch_id
		, return_number
		, sale_id
		, refund_method
		, reason
		, returned_at
		, shift_id
		, created_by
		, created_at
		, updated_by
		, updated_at
	) VALUES (COALESCE($7, uuidv7()), $1, $2, $3, $4, NULLIF($5, ''), $6, $8, $9, $10, $9, $10)
	RETURNING id`,
		request.BranchID, returnNumber, request.SaleID, request.RefundMethod, request.Reason, request.At, request.ID, request.ShiftID, by(ctx), request.SavedAt())
}

func (q *returnRepository) CreateReturnItem(ctx context.Context, tx pgx.Tx, returnID uuid.UUID, request *models.ReturnItem) error {
	ctxt := "ReturnRepository-CreateReturnItem"
	_, err := execute(ctx, tx, ctxt, `INSERT INTO return_items (
		return_id
		, product_id
		, product_name
		, quantity
		, unit_price
		, subtotal
	) VALUES ($1, $2, $3, $4, $5, $6)`, returnID, request.ProductID, request.ProductName, request.Quantity, request.UnitPrice, request.Subtotal)
	return err
}

func (q *returnRepository) SetRefundAmount(ctx context.Context, tx pgx.Tx, returnID uuid.UUID, amount float64, at time.Time) error {
	ctxt := "ReturnRepository-SetRefundAmount"
	if _, err := execute(ctx, tx, ctxt, "UPDATE returns SET refund_amount = $2 WHERE id = $1", returnID, amount); err != nil {
		return err
	}
	// the return is complete now
	return auditNew(ctx, tx, ctxt, "returns", at, returnID)
}

func (q *returnRepository) FindSaleLine(ctx context.Context, tx pgx.Tx, saleID, productID uuid.UUID) (*models.SoldQuantity, error) {
	ctxt := "ReturnRepository-FindSaleLine"
	return queryRow[models.SoldQuantity](ctx, tx, ctxt, `SELECT t.product_id
		, MAX(CONCAT_WS(' / ', t.product_name, t.variant_name)) AS product_name
		, SUM(t.quantity) AS quantity
		, COALESCE(ROUND(SUM(t.subtotal) / NULLIF(SUM(t.quantity), 0), 2), 0) AS unit_price
	FROM sale_items t
	WHERE t.sale_id = $1
		AND t.product_id = $2
	GROUP BY t.product_id`, saleID, productID)
}

func (q *returnRepository) FindReturnedQuantity(ctx context.Context, tx pgx.Tx, saleID, productID, exceptReturnID uuid.UUID) (float64, error) {
	ctxt := "ReturnRepository-FindReturnedQuantity"
	return queryValue[float64](ctx, tx, ctxt, `SELECT COALESCE(SUM(ri.quantity), 0)::float8
	FROM return_items ri
	JOIN returns r ON r.id = ri.return_id
	WHERE r.sale_id = $1
		AND ri.product_id = $2
		AND r.id <> $3
		AND r.deleted_at IS NULL`, saleID, productID, exceptReturnID)
}
