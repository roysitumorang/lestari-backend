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

type SaleRepository interface {
	FindSales(ctx context.Context, request *models.SaleFilter) ([]*models.Sale, int64, error)
	// FindSale returns a sale with its items and fees.
	FindSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error)
	// LockSale locks a sale and returns its receipt number.
	LockSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error)
	NextReceiptNumber(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, at time.Time) (string, error)
	// LockSaleProduct locks a product for the transaction; an unknown product is ErrProductNotFound.
	LockSaleProduct(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (*models.SaleProduct, error)
	// LockSoldProduct is LockSaleProduct for a sale that already happened: a product deleted since is found too.
	LockSoldProduct(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (*models.SaleProduct, error)
	// FindUnitCost is the purchase price of a product, 0 when it does not exist.
	FindUnitCost(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (float64, error)
	FindSaleTax(ctx context.Context, tx pgx.Tx, branchID, taxID uuid.UUID) (*models.SaleTax, error)
	FindSaleFee(ctx context.Context, tx pgx.Tx, branchID, feeID uuid.UUID) (*models.SaleFeeRule, error)
	// FindMDR is the merchant discount rate of the active payment method of a type, nil without one.
	FindMDR(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, paymentMethod string) (*models.MDR, error)
	// CreateSale stores the sale under its id, or fills one made by the database when it has none.
	CreateSale(ctx context.Context, tx pgx.Tx, request *models.SaleRecord) error
	CreateSaleItem(ctx context.Context, tx pgx.Tx, request *models.SaleItemRecord) error
	CreateSaleFee(ctx context.Context, tx pgx.Tx, saleID uuid.UUID, request *models.SaleFee) error
	// FindSoldQuantities is what the customer still has of a sale: sold, less what came back.
	FindSoldQuantities(ctx context.Context, tx pgx.Tx, saleID uuid.UUID) ([]*models.SoldQuantity, error)
	DeleteSale(ctx context.Context, tx pgx.Tx, saleID uuid.UUID, deletion *models.Deletion) error
}

type saleRepository struct {
	base
}

func NewSaleRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) SaleRepository {
	return &saleRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

const (
	saleColumns = `t.id
		, t.sold_at
		, t.created_at
		, t.updated_at
		, t.receipt_number
		, t.created_by AS cashier_id
		, u.name AS cashier_name
		, t.payment_method
		, t.subtotal
		, t.discount_total
		, t.tax_name
		, t.tax_total
		, t.service_charge
		, t.fee_total
		, t.rounding
		, t.grand_total
		, t.paid_amount
		, t.change_amount
		, t.profit
		, t.label
		, t.note`
	saleFrom = `
	FROM sales t
	JOIN users u ON u.id = t.created_by `
)

var mapSaleSortExpressions = map[string]string{
	"sold_at": "t.sold_at", "created_at": "t.created_at", "receipt_number": "t.receipt_number", "cashier_name": "u.name",
	"payment_method": "t.payment_method", "subtotal": "t.subtotal", "discount_total": "t.discount_total",
	"tax_total": "t.tax_total", "grand_total": "t.grand_total", "paid_amount": "t.paid_amount", "profit": "t.profit",
}

func (q *saleRepository) FindSales(ctx context.Context, request *models.SaleFilter) ([]*models.Sale, int64, error) {
	ctxt := "SaleRepository-FindSales"
	var cond conditions
	cond.add("t.branch_id = $%d", request.BranchID)
	cond.raw("t.deleted_at IS NULL")
	if request.Keyword != "" {
		cond.add("(t.receipt_number ILIKE $%d OR t.label ILIKE $%d)", "%"+request.Keyword+"%")
	}
	if request.CashierID != nil {
		cond.add("t.created_by = $%d", *request.CashierID)
	}
	if request.PaymentMethod != "" {
		cond.add("t.payment_method = $%d", request.PaymentMethod)
	}
	if request.StartDate != "" {
		cond.add("t.sold_at::date >= $%d::date", request.StartDate)
	}
	if request.EndDate != "" {
		cond.add("t.sold_at::date <= $%d::date", request.EndDate)
	}
	where := cond.where()
	total, err := queryValue[int64](ctx, q.dbRead, ctxt, "SELECT COUNT(1)"+saleFrom+where, cond.params...)
	if err != nil || total == 0 {
		return []*models.Sale{}, 0, err
	}
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString("SELECT ")
	_, _ = sb.WriteString(saleColumns)
	_, _ = sb.WriteString(saleFrom)
	_, _ = sb.WriteString(where)
	_, _ = sb.WriteString(orderBy(request.Sortings, mapSaleSortExpressions, "t.sold_at DESC, t.id DESC"))
	_, _ = sb.WriteString(paginate(request.Limit, request.Page))
	response, err := queryRows[models.Sale](ctx, q.dbRead, ctxt, sb.String(), cond.params...)
	return response, total, err
}

func (q *saleRepository) FindSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error) {
	ctxt := "SaleRepository-FindSale"
	response, err := queryRow[models.Sale](ctx, q.reader(tx), ctxt, "SELECT "+saleColumns+`
		, COALESCE((
			SELECT JSON_AGG(JSON_BUILD_OBJECT(
				'id', i.id
				, 'product_id', i.product_id
				, 'product_name', i.product_name
				, 'variant_name', i.variant_name
				, 'quantity', i.quantity
				, 'unit_price', i.unit_price
				, 'discount_amount', i.discount_amount
				, 'subtotal', i.subtotal
			) ORDER BY i.id)
			FROM sale_items i
			WHERE i.sale_id = t.id
		), '[]') AS items
		, COALESCE((
			SELECT JSON_AGG(JSON_BUILD_OBJECT('fee_name', f.fee_name, 'amount', f.amount) ORDER BY f.id)
			FROM sale_fees f
			WHERE f.sale_id = t.id
		), '[]') AS fees`+saleFrom+`
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL`, saleID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrSaleNotFound
	}
	return response, err
}

func (q *saleRepository) LockSale(ctx context.Context, tx pgx.Tx, branchID, saleID uuid.UUID) (*models.Sale, error) {
	ctxt := "SaleRepository-LockSale"
	response, err := queryRow[models.Sale](ctx, tx, ctxt, `SELECT t.id
		, t.receipt_number
	FROM sales t
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL
	FOR UPDATE`, saleID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrSaleNotFound
	}
	return response, err
}

func (q *saleRepository) NextReceiptNumber(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, at time.Time) (string, error) {
	ctxt := "SaleRepository-NextReceiptNumber"
	return nextNumber(ctx, tx, ctxt, "S", at.In(helperLocation()).Format("20060102"), "sales", "receipt_number", "branch_id", branchID)
}

func (q *saleRepository) LockSaleProduct(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (*models.SaleProduct, error) {
	return q.lockProduct(ctx, tx, "SaleRepository-LockSaleProduct", branchID, productID, false)
}

func (q *saleRepository) LockSoldProduct(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (*models.SaleProduct, error) {
	return q.lockProduct(ctx, tx, "SaleRepository-LockSoldProduct", branchID, productID, true)
}

func (q *saleRepository) lockProduct(ctx context.Context, tx pgx.Tx, ctxt string, branchID, productID uuid.UUID, withDeleted bool) (*models.SaleProduct, error) {
	response, err := queryRow[models.SaleProduct](ctx, tx, ctxt, `SELECT t.id
		, t.name
		, t.category_id
		, t.selling_price
		, t.purchase_price
		, t.price_type
		, t.discount_type
		, t.discount_value
		, t.wholesale_prices
		, t.ingredients
		, t.variant_name
		, t.has_variants
		, t.is_available
		, t.track_stock
		, t.stock
	FROM product_details t
	WHERE t.id = $1
		AND t.branch_id = $2
		AND ($3 OR t.deleted_at IS NULL)
	FOR NO KEY UPDATE`, productID, branchID, withDeleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrProductNotFound
	}
	return response, err
}

func (q *saleRepository) FindUnitCost(ctx context.Context, tx pgx.Tx, branchID, productID uuid.UUID) (float64, error) {
	ctxt := "SaleRepository-FindUnitCost"
	response, err := queryValue[float64](ctx, q.reader(tx), ctxt, `SELECT t.purchase_price::float8
	FROM product_details t
	WHERE t.id = $1
		AND t.branch_id = $2`, productID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return response, err
}

func (q *saleRepository) FindSaleTax(ctx context.Context, tx pgx.Tx, branchID, taxID uuid.UUID) (*models.SaleTax, error) {
	ctxt := "SaleRepository-FindSaleTax"
	response, err := queryRow[models.SaleTax](ctx, q.reader(tx), ctxt, `SELECT t.name
		, t.rate
		, t.is_inclusive
	FROM taxes t
	WHERE t.id = $1
		AND t.store_id = (SELECT b.store_id FROM branches b WHERE b.id = $2)
		AND t.deleted_at IS NULL`, taxID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrTaxNotFound
	}
	return response, err
}

func (q *saleRepository) FindSaleFee(ctx context.Context, tx pgx.Tx, branchID, feeID uuid.UUID) (*models.SaleFeeRule, error) {
	ctxt := "SaleRepository-FindSaleFee"
	response, err := queryRow[models.SaleFeeRule](ctx, q.reader(tx), ctxt, `SELECT t.name
		, t.amount_type
		, t.amount
	FROM fees t
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL`, feeID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrFeeNotFound
	}
	return response, err
}

func (q *saleRepository) FindMDR(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, paymentMethod string) (*models.MDR, error) {
	ctxt := "SaleRepository-FindMDR"
	response, err := queryRow[models.MDR](ctx, q.reader(tx), ctxt, `SELECT t.mdr_type
		, t.mdr_value
	FROM payment_methods t
	WHERE t.branch_id = $1
		AND t.type = $2
		AND t.is_active
		AND t.deleted_at IS NULL
	ORDER BY t.id
	LIMIT 1`, branchID, paymentMethod)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return response, err
}

func (q *saleRepository) CreateSale(ctx context.Context, tx pgx.Tx, request *models.SaleRecord) (err error) {
	ctxt := "SaleRepository-CreateSale"
	request.ID, err = queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO sales (
		id
		, branch_id
		, receipt_number
		, sold_at
		, created_by
		, shift_id
		, payment_method
		, subtotal
		, discount_total
		, tax_id
		, tax_name
		, tax_rate
		, tax_total
		, service_charge
		, fee_total
		, rounding
		, grand_total
		, paid_amount
		, change_amount
		, cost_total
		, profit
		, mdr_rate
		, mdr_amount
		, label
		, note
		, created_at
		, updated_at
		, updated_by
	) VALUES (COALESCE($26, uuidv7()), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23,
		$24, $25, $25, $4)
	RETURNING id`,
		request.BranchID, request.ReceiptNumber, request.SoldAt, by(ctx), request.ShiftID, request.PaymentMethod,
		request.Subtotal, request.DiscountTotal, request.TaxID, request.TaxName, request.TaxRate, request.TaxTotal, request.ServiceCharge,
		request.FeeTotal, request.Rounding, request.GrandTotal, request.PaidAmount, request.ChangeAmount, request.CostTotal, request.Profit,
		request.MDRRate, request.MDRAmount, request.Label, request.Note, request.CreatedAt, nullID(request.ID))
	if IsUniqueViolation(err) {
		return models.ErrSaleConflict
	}
	if IsForeignKeyViolation(err) {
		return models.ErrReferenceNotFound
	}
	if err != nil {
		return err
	}
	return auditNew(ctx, tx, ctxt, "sales", request.CreatedAt, request.ID)
}

func (q *saleRepository) CreateSaleItem(ctx context.Context, tx pgx.Tx, request *models.SaleItemRecord) error {
	ctxt := "SaleRepository-CreateSaleItem"
	_, err := execute(ctx, tx, ctxt, `INSERT INTO sale_items (
		sale_id
		, product_id
		, product_name
		, variant_name
		, category_id
		, quantity
		, unit_price
		, unit_cost
		, discount_amount
		, subtotal
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		request.SaleID, request.ProductID, request.ProductName, request.VariantName, request.CategoryID, request.Quantity, request.UnitPrice,
		request.UnitCost, request.DiscountAmount, request.Subtotal)
	return err
}

func (q *saleRepository) CreateSaleFee(ctx context.Context, tx pgx.Tx, saleID uuid.UUID, request *models.SaleFee) error {
	ctxt := "SaleRepository-CreateSaleFee"
	_, err := execute(ctx, tx, ctxt, "INSERT INTO sale_fees (sale_id, fee_name, amount) VALUES ($1, $2, $3)", saleID, request.FeeName, request.Amount)
	return err
}

func (q *saleRepository) FindSoldQuantities(ctx context.Context, tx pgx.Tx, saleID uuid.UUID) ([]*models.SoldQuantity, error) {
	ctxt := "SaleRepository-FindSoldQuantities"
	return queryRows[models.SoldQuantity](ctx, q.reader(tx), ctxt, `SELECT x.product_id
		, x.product_name
		, x.quantity
	FROM (
		SELECT t.product_id
			, MAX(t.product_name) AS product_name
			, SUM(t.quantity) - COALESCE((
				SELECT SUM(ri.quantity)
				FROM return_items ri
				JOIN returns r ON r.id = ri.return_id
				WHERE r.sale_id = $1
					AND r.deleted_at IS NULL
					AND ri.product_id = t.product_id
			), 0) AS quantity
		FROM sale_items t
		WHERE t.sale_id = $1
			AND t.product_id IS NOT NULL
		GROUP BY t.product_id
	) x
	WHERE x.quantity > 0
	ORDER BY x.product_id`, saleID)
}

func (q *saleRepository) DeleteSale(ctx context.Context, tx pgx.Tx, saleID uuid.UUID, deletion *models.Deletion) error {
	ctxt := "SaleRepository-DeleteSale"
	// the money it brought in is gone, and so is what was refunded of it
	if _, err := deleteRows(ctx, tx, ctxt, "returns", "WHERE t.sale_id = $1 AND t.deleted_at IS NULL", []any{saleID}, deletion); err != nil {
		return err
	}
	_, err := deleteRows(ctx, tx, ctxt, "sales", "WHERE t.id = $1 AND t.deleted_at IS NULL", []any{saleID}, deletion)
	return err
}
