package repositories

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/pools"
)

type ProductRepository interface {
	FindProducts(
		ctx context.Context,
		request *models.ProductFilter,
	) ([]*models.Product, int64, error)
	FindProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.ProductFilter,
	) (*models.Product, error)
	CreateProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Product,
	) (*models.Product, error)
	UpdateProduct(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Product,
	) (*models.Product, error)
	DeleteProducts(
		ctx context.Context,
		tx pgx.Tx,
		request *models.ProductFilter,
		deletion *models.Deletion,
	) (int64, error)
	// NextSKU is the next free automatic SKU (P000001, P000002 …) of the store of a branch; with a nil tx the read pool is used.
	NextSKU(
		ctx context.Context,
		tx pgx.Tx,
		branchID uuid.UUID,
	) (string, error)
	// NextBarcode is the next free EAN-13 barcode of the store, for goods without one of their manufacturer.
	NextBarcode(
		ctx context.Context,
		tx pgx.Tx,
		storeID uuid.UUID,
	) (string, error)
	// SKUExists tells whether another product of the store of the branch (other than exceptProductID) has this SKU.
	SKUExists(
		ctx context.Context,
		tx pgx.Tx,
		branchID uuid.UUID,
		sku string,
		exceptProductID *uuid.UUID,
	) (bool, error)
	// LockForVariants locks a product and its stock in every branch before it becomes a parent. It tells whether a
	// branch still has stock of it, and names a product whose recipe uses it.
	LockForVariants(
		ctx context.Context,
		tx pgx.Tx,
		productID uuid.UUID,
	) (hasStock bool, usedIn string, err error)
	// SetHasVariants makes the products parents when they have variants, and ordinary products when they don't.
	SetHasVariants(
		ctx context.Context,
		tx pgx.Tx,
		updatedAt time.Time,
		productIDs ...uuid.UUID,
	) error
	// UpdateInherited gives the variants of a parent what they take from it: the shared attributes, and those of the
	// branch.
	UpdateInherited(
		ctx context.Context,
		tx pgx.Tx,
		parentID,
		branchID uuid.UUID,
		updatedAt time.Time,
	) error
	// FindUsedVariants names the variants of productIDs that records or stock movements refer to.
	FindUsedVariants(
		ctx context.Context,
		tx pgx.Tx,
		productIDs ...uuid.UUID,
	) ([]string, error)
	// FindParents names the products of productIDs that have variants.
	FindParents(
		ctx context.Context,
		tx pgx.Tx,
		productIDs ...uuid.UUID,
	) ([]string, error)
}

type productRepository struct {
	dbRead,
	dbWrite *pgxpool.Pool
}

func NewProductRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) ProductRepository {
	return &productRepository{
		dbRead:  dbRead,
		dbWrite: dbWrite,
	}
}

// The price, cost and stock of a parent come from its variants: the lowest ones and the sum.
const (
	productVariants      = "FROM product_details v WHERE v.parent_id = t.id AND v.branch_id = t.branch_id AND v.deleted_at IS NULL"
	productSellingPrice  = "(CASE WHEN t.has_variants THEN (SELECT COALESCE(MIN(v.selling_price), 0) " + productVariants + ") ELSE t.selling_price END)"
	productPurchasePrice = "(CASE WHEN t.has_variants THEN (SELECT COALESCE(MIN(v.purchase_price), 0) " + productVariants + ") ELSE t.purchase_price END)"
	productStock         = "(CASE WHEN t.has_variants THEN (SELECT COALESCE(SUM(v.stock), 0) " + productVariants + ") ELSE t.stock END)"
)

// productColumns is the SELECT list of product_details (alias t), in the order scanProduct reads it.
const productColumns = `t.id
	, t.store_id
	, t.branch_id
	, t.branch_product_id
	, t.parent_id
	, t.variant_name
	, t.display_name
	, t.has_variants
	, t.image_url
	, t.name
	, t.item_type
	, t.sku
	, t.barcode
	, t.category_id
	, (SELECT r.name FROM categories r WHERE r.id = t.category_id)
	, t.unit
	, ` + productSellingPrice + `::float8
	, ` + productPurchasePrice + `::float8
	, t.price_type
	, t.tax_id
	, (SELECT r.name FROM taxes r WHERE r.id = t.tax_id)
	, t.discount_type
	, t.discount_value::float8
	, t.wholesale_prices
	, t.track_stock
	, ` + productStock + `::float8
	, t.minimum_stock::float8
	, t.is_available
	, t.shelf_location
	, t.weight_grams::float8
	, t.track_imei
	, t.units
	, COALESCE((
		SELECT JSON_AGG(JSON_BUILD_OBJECT(
			'id', v.id
			, 'name', v.variant_name
			, 'sku', v.sku
			, 'barcode', v.barcode
			, 'selling_price', v.selling_price
			, 'purchase_price', v.purchase_price
			, 'stock', v.stock
			, 'minimum_stock', v.minimum_stock
			, 'is_available', v.is_available
		) ORDER BY v.id)
		` + productVariants + `
	), '[]')
	, t.ingredients
	, t.description
	, t.created_at
	, t.updated_at`

// productSortings maps the sortable fields to their SQL expressions.
var productSortings = map[string]string{
	"id":               "t.id",
	"created_at":       "t.created_at",
	"updated_at":       "t.updated_at",
	"image_url":        "t.image_url",
	"name":             "t.name",
	"item_type":        "t.item_type",
	"sku":              "t.sku",
	"barcode":          "t.barcode",
	"category_id":      "t.category_id",
	"unit":             "t.unit",
	"selling_price":    productSellingPrice,
	"purchase_price":   productPurchasePrice,
	"price_type":       "t.price_type",
	"tax_id":           "t.tax_id",
	"discount_type":    "t.discount_type",
	"discount_value":   "t.discount_value",
	"wholesale_prices": "t.wholesale_prices",
	"track_stock":      "t.track_stock",
	"stock":            productStock,
	"minimum_stock":    "t.minimum_stock",
	"shelf_location":   "t.shelf_location",
	"weight_grams":     "t.weight_grams",
	"track_imei":       "t.track_imei",
	"units":            "t.units",
	"ingredients":      "t.ingredients",
	"description":      "t.description",
	"category.name":    "(SELECT r.name FROM categories r WHERE r.id = t.category_id)",
	"tax.name":         "(SELECT r.name FROM taxes r WHERE r.id = t.tax_id)",
}

func scanProduct(row pgx.Row) (*models.Product, error) {
	var response models.Product
	var categoryName *string
	var taxName *string
	err := row.Scan(
		&response.ID,
		&response.StoreID,
		&response.BranchID,
		&response.BranchProductID,
		&response.ParentID,
		&response.VariantName,
		&response.DisplayName,
		&response.HasVariants,
		&response.ImageURL,
		&response.Name,
		&response.ItemType,
		&response.SKU,
		&response.Barcode,
		&response.CategoryID,
		&categoryName,
		&response.Unit,
		&response.SellingPrice,
		&response.PurchasePrice,
		&response.PriceType,
		&response.TaxID,
		&taxName,
		&response.DiscountType,
		&response.DiscountValue,
		&response.WholesalePrices,
		&response.TrackStock,
		&response.Stock,
		&response.MinimumStock,
		&response.IsAvailable,
		&response.ShelfLocation,
		&response.WeightGrams,
		&response.TrackIMEI,
		&response.Units,
		&response.Variants,
		&response.Ingredients,
		&response.Description,
		&response.CreatedAt,
		&response.UpdatedAt,
	)
	response.Category = models.NewReference(response.CategoryID, categoryName)
	response.Tax = models.NewReference(response.TaxID, taxName)
	return &response, err
}

func (q *productRepository) FindProducts(
	ctx context.Context,
	request *models.ProductFilter,
) ([]*models.Product, int64, error) {
	ctxt := "ProductRepository-FindProducts"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	condition, params := q.buildCondition(request, sb)
	sb.Reset()
	_, _ = fmt.Fprintf(sb, "SELECT COUNT(1) FROM product_details t %s", condition)
	var total int64
	err := q.dbRead.QueryRow(ctx, sb.String(), params...).Scan(&total)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return nil, 0, helper.Unexpected(err)
	}
	response := []*models.Product{}
	if total == 0 {
		return response, 0, nil
	}
	sb.Reset()
	_, _ = fmt.Fprintf(sb, "SELECT %s FROM product_details t %s ORDER BY ", productColumns, condition)
	if len(request.Sortings) == 0 {
		_, _ = sb.WriteString("t.id DESC")
	}
	for i, item := range request.Sortings {
		if i > 0 {
			_, _ = sb.WriteString(", ")
		}
		// the expression comes from productSortings, never from the request text
		_, _ = fmt.Fprintf(sb, "%s %s NULLS LAST, t.id %s", productSortings[item.Field], item.Direction, item.Direction)
	}
	if request.Limit > 0 {
		_, _ = fmt.Fprintf(sb, " LIMIT %d OFFSET %d", request.Limit, max(request.Page-1, 0)*request.Limit)
	}
	rows, err := q.dbRead.Query(ctx, sb.String(), params...)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrQuery")
		return nil, 0, helper.Unexpected(err)
	}
	defer rows.Close()
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
			return nil, 0, helper.Unexpected(err)
		}
		response = append(response, product)
	}
	if err = rows.Err(); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrRows")
		return nil, 0, helper.Unexpected(err)
	}
	return response, total, nil
}

// FindProduct returns the first product of the filter. Inside a transaction pass tx so the read sees its writes; with a
// nil tx the read pool is used.
func (q *productRepository) FindProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.ProductFilter,
) (*models.Product, error) {
	ctxt := "ProductRepository-FindProduct"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	condition, params := q.buildCondition(request, sb)
	sb.Reset()
	_, _ = fmt.Fprintf(sb, "SELECT %s FROM product_details t %s LIMIT 1", productColumns, condition)
	_, _ = sb.WriteString(lockRow(tx))
	var row pgx.Row
	if tx != nil {
		row = tx.QueryRow(ctx, sb.String(), params...)
	} else {
		row = q.dbRead.QueryRow(ctx, sb.String(), params...)
	}
	response, err := scanProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrProductNotFound
	}
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return nil, helper.Unexpected(err)
	}
	return response, nil
}

// CreateProduct stores the product once for the store and gives every branch its own prices and stock: the branch
// that adds it gets the stock of the request, the others start without any.
func (q *productRepository) CreateProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Product,
) (*models.Product, error) {
	ctxt := "ProductRepository-CreateProduct"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString(`INSERT INTO products (
		store_id
		, image_url
		, name
		, item_type
		, sku
		, barcode
		, category_id
		, unit
		, tax_id
		, track_stock
		, weight_grams
		, track_imei
		, ingredients
		, description
		, created_at
		, updated_at
		, parent_id
		, variant_name
		, created_by
		, updated_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14, $15, $16, $17, $18, $19, $19)
	RETURNING id`)
	id, err := queryValue[uuid.UUID](ctx, tx, ctxt, sb.String(),
		request.StoreID,
		request.ImageURL,
		request.Name,
		request.ItemType,
		request.SKU,
		request.Barcode,
		request.CategoryID,
		request.Unit,
		request.TaxID,
		request.TrackStock,
		request.WeightGrams,
		request.TrackIMEI,
		request.Ingredients,
		request.Description,
		request.CreatedAt,
		request.UpdatedAt,
		request.ParentID,
		request.VariantName,
		by(ctx),
	)
	if err != nil {
		return nil, writeError(err, models.ErrProductConflict)
	}
	sb.Reset()
	_, _ = sb.WriteString(`INSERT INTO branch_products (
		branch_id
		, product_id
		, selling_price
		, purchase_price
		, price_type
		, discount_type
		, discount_value
		, wholesale_prices
		, units
		, is_available
		, stock
		, minimum_stock
		, shelf_location
		, created_at
		, updated_at
		, created_by
		, updated_by
	)
	SELECT b.id
		, $3
		, $4
		, $5
		, $6
		, $7
		, $8
		, $9::jsonb
		, $10::jsonb
		, $11
		, CASE WHEN b.id = $2 THEN $12 ELSE 0 END
		, $13
		, CASE WHEN b.id = $2 THEN $14 END
		, $15
		, $16
		, $17
		, $17
	FROM branches b
	WHERE b.store_id = $1`)
	if _, err = execute(ctx, tx, ctxt, sb.String(),
		request.StoreID,
		request.BranchID,
		id,
		request.SellingPrice,
		request.PurchasePrice,
		request.PriceType,
		request.DiscountType,
		request.DiscountValue,
		request.WholesalePrices,
		request.Units,
		request.IsAvailable,
		request.Stock,
		request.MinimumStock,
		request.ShelfLocation,
		request.CreatedAt,
		request.UpdatedAt,
		by(ctx),
	); err != nil {
		return nil, err
	}
	key, err := queryValue[uuid.UUID](ctx, tx, ctxt, "SELECT t.id FROM branch_products t WHERE t.branch_id = $1 AND t.product_id = $2", request.BranchID, id)
	if err != nil {
		return nil, err
	}
	if err = auditNew(ctx, tx, ctxt, "branch_products", request.CreatedAt, key); err != nil {
		return nil, err
	}
	return q.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(request.BranchID).WithProductIDs(id))
}

// UpdateProduct locks the product and writes only the attributes whose value differs from the stored one: the
// shared ones for every branch, prices and shelf for the branch of the request. updated_at of a row is set to
// request.UpdatedAt (the caller's time.Now()) only when something in that row changed.
func (q *productRepository) UpdateProduct(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Product,
) (*models.Product, error) {
	ctxt := "ProductRepository-UpdateProduct"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = fmt.Fprintf(sb, `SELECT %s
	FROM product_details t
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL
	FOR NO KEY UPDATE`, productColumns)
	current, err := scanProduct(tx.QueryRow(ctx, sb.String(), request.ID, request.BranchID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrProductNotFound
	}
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return nil, helper.Unexpected(err)
	}
	var shared, branch changes
	shared.set(!equalPtr(current.ImageURL, request.ImageURL), "image_url", request.ImageURL)
	shared.set(current.Name != request.Name, "name", request.Name)
	shared.set(!equalPtr(current.VariantName, request.VariantName), "variant_name", request.VariantName)
	shared.set(current.ItemType != request.ItemType, "item_type", request.ItemType)
	shared.set(current.SKU != request.SKU, "sku", request.SKU)
	shared.set(!equalPtr(current.Barcode, request.Barcode), "barcode", request.Barcode)
	shared.set(!equalPtr(current.CategoryID, request.CategoryID), "category_id", request.CategoryID)
	shared.set(!equalPtr(current.Unit, request.Unit), "unit", request.Unit)
	shared.set(!equalPtr(current.TaxID, request.TaxID), "tax_id", request.TaxID)
	shared.set(current.TrackStock != request.TrackStock, "track_stock", request.TrackStock)
	shared.set(!equalPtr(current.WeightGrams, request.WeightGrams), "weight_grams", request.WeightGrams)
	shared.set(current.TrackIMEI != request.TrackIMEI, "track_imei", request.TrackIMEI)
	shared.set(!equalJSON(current.Ingredients, request.Ingredients), "ingredients", request.Ingredients, "::jsonb")
	shared.set(!equalPtr(current.Description, request.Description), "description", request.Description)
	if !current.HasVariants {
		branch.set(current.SellingPrice != request.SellingPrice, "selling_price", request.SellingPrice)
		branch.set(current.PurchasePrice != request.PurchasePrice, "purchase_price", request.PurchasePrice)
	}
	branch.set(current.PriceType != request.PriceType, "price_type", request.PriceType)
	branch.set(!equalPtr(current.DiscountType, request.DiscountType), "discount_type", request.DiscountType)
	branch.set(!equalPtr(current.DiscountValue, request.DiscountValue), "discount_value", request.DiscountValue)
	branch.set(!equalJSON(current.WholesalePrices, request.WholesalePrices), "wholesale_prices", request.WholesalePrices, "::jsonb")
	branch.set(!equalJSON(current.Units, request.Units), "units", request.Units, "::jsonb")
	branch.set(current.IsAvailable != request.IsAvailable, "is_available", request.IsAvailable)
	branch.set(!equalPtr(current.MinimumStock, request.MinimumStock), "minimum_stock", request.MinimumStock)
	branch.set(!equalPtr(current.ShelfLocation, request.ShelfLocation), "shelf_location", request.ShelfLocation)
	if len(shared.sets)+len(branch.sets) > 0 {
		// one entry of the activity log for both rows
		if err = audit(ctx, tx, ctxt, auditUpdated, "branch_products", "", request.UpdatedAt, func() error {
			if err := shared.write(ctx, tx, ctxt, "products", current.ID, request.UpdatedAt); err != nil {
				return err
			}
			return branch.write(ctx, tx, ctxt, "branch_products", current.BranchProductID, request.UpdatedAt)
		}, current.BranchProductID); err != nil {
			return nil, writeError(err, models.ErrProductConflict)
		}
	}
	return q.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(request.BranchID).WithProductIDs(request.ID))
}

// DeleteProducts marks the products of the filter and their variants as deleted, for every branch of the store, and
// returns how many of the filter went.
func (q *productRepository) DeleteProducts(
	ctx context.Context,
	tx pgx.Tx,
	request *models.ProductFilter,
	deletion *models.Deletion,
) (int64, error) {
	ctxt := "ProductRepository-DeleteProducts"
	params := []any{request.ProductIDs, request.BranchIDs}
	const condition = "t.store_id IN (SELECT b.store_id FROM branches b WHERE b.id = ANY($2)) AND t.deleted_at IS NULL"
	deleted, err := deleteRows(ctx, tx, ctxt, "products", "WHERE t.id = ANY($1) AND "+condition, params, deletion)
	if err != nil {
		return 0, err
	}
	_, err = deleteRows(ctx, tx, ctxt, "products", "WHERE t.parent_id = ANY($1) AND "+condition, params, deletion)
	return deleted, err
}

func (q *productRepository) buildCondition(request *models.ProductFilter, sb *strings.Builder) (condition string, params []any) {
	conds := []string{"t.deleted_at IS NULL"}
	if len(request.ProductIDs) > 0 {
		params = append(params, request.ProductIDs)
		if request.Sellable {
			// a parent stands for its variants
			conds = append(conds, helper.Sprintf("(t.id = ANY($%d) OR t.parent_id = ANY($%d))", len(params), len(params)))
		} else {
			conds = append(conds, helper.Sprintf("t.id = ANY($%d)", len(params)))
		}
	}
	if request.Sellable {
		conds = append(conds, "NOT t.has_variants")
	} else if len(request.ProductIDs) == 0 && request.SKU == "" {
		conds = append(conds, "t.parent_id IS NULL")
	}
	if len(request.BranchIDs) > 0 {
		params = append(params, request.BranchIDs)
		conds = append(conds, helper.Sprintf("t.branch_id = ANY($%d)", len(params)))
	}
	if request.ItemType != nil {
		params = append(params, *request.ItemType)
		conds = append(conds, helper.Sprintf("t.item_type = $%d", len(params)))
	}
	if request.CategoryID != nil {
		params = append(params, *request.CategoryID)
		conds = append(conds, helper.Sprintf("t.category_id = $%d", len(params)))
	}
	if request.StockStatus != "" {
		params = append(params, request.StockStatus)
		// a parent matches when one of its variants does
		status := func(alias string) string {
			return strings.ReplaceAll(helper.Sprintf("(CASE $%d WHEN 'in_stock' THEN x.stock > 0 WHEN 'low' THEN x.minimum_stock IS NOT NULL AND x.stock <= x.minimum_stock AND x.stock > 0 WHEN 'out' THEN x.stock <= 0 ELSE true END)", len(params)), "x.", alias+".")
		}
		conds = append(conds, helper.Sprintf("(CASE WHEN t.has_variants THEN EXISTS(SELECT 1 %s AND %s) ELSE %s END)", productVariants, status("v"), status("t")))
	}
	if request.SKU != "" {
		params = append(params, request.SKU)
		conds = append(conds, helper.Sprintf("LOWER(t.sku) = LOWER($%d)", len(params)))
	}
	if request.Keyword != "" {
		params = append(params, "%"+request.Keyword+"%")
		n := len(params)
		conds = append(conds, helper.Sprintf("(t.display_name ILIKE $%d OR t.sku ILIKE $%d OR t.barcode ILIKE $%d OR t.has_variants AND EXISTS(SELECT 1 %s AND (v.display_name ILIKE $%d OR v.sku ILIKE $%d OR v.barcode ILIKE $%d)))", n, n, n, productVariants, n, n, n))
	}
	if len(conds) > 0 {
		sb.Reset()
		_, _ = sb.WriteString("WHERE ")
		_, _ = sb.WriteString(strings.Join(conds, " AND "))
		condition = sb.String()
	}
	return
}

func (q *productRepository) NextSKU(
	ctx context.Context,
	tx pgx.Tx,
	branchID uuid.UUID,
) (string, error) {
	ctxt := "ProductRepository-NextSKU"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString(`SELECT COALESCE(MAX(NULLIF(REGEXP_REPLACE(t.sku, '^P', ''), '')::bigint), 0) + 1
	FROM products t
	WHERE t.store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1)
		AND t.sku ~ '^P[0-9]{1,15}$'`)
	var row pgx.Row
	if tx != nil {
		row = tx.QueryRow(ctx, sb.String(), branchID)
	} else {
		row = q.dbRead.QueryRow(ctx, sb.String(), branchID)
	}
	var next int64
	if err := row.Scan(&next); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return "", helper.Unexpected(err)
	}
	return helper.Sprintf("P%06d", next), nil
}

func (q *productRepository) SKUExists(
	ctx context.Context,
	tx pgx.Tx,
	branchID uuid.UUID,
	sku string,
	exceptProductID *uuid.UUID,
) (bool, error) {
	ctxt := "ProductRepository-SKUExists"
	sb := pools.BuilderPool.Get()
	defer pools.BuilderPool.Put(sb)
	sb.Reset()
	_, _ = sb.WriteString(`SELECT EXISTS(
		SELECT 1
		FROM products t
		WHERE t.store_id = (SELECT b.store_id FROM branches b WHERE b.id = $1)
			AND LOWER(t.sku) = LOWER($2)
			AND t.deleted_at IS NULL`)
	params := []any{branchID, sku}
	if exceptProductID != nil {
		params = append(params, *exceptProductID)
		_, _ = fmt.Fprintf(sb, " AND t.id <> $%d", len(params))
	}
	_, _ = sb.WriteString(")")
	var exists bool
	var db Querier = q.dbRead
	if tx != nil {
		db = tx
	}
	if err := db.QueryRow(ctx, sb.String(), params...).Scan(&exists); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return false, helper.Unexpected(err)
	}
	return exists, nil
}

func (q *productRepository) LockForVariants(ctx context.Context, tx pgx.Tx, productID uuid.UUID) (hasStock bool, usedIn string, err error) {
	ctxt := "ProductRepository-LockForVariants"
	if _, err = execute(ctx, tx, ctxt, "SELECT 1 FROM products t WHERE t.id = $1 FOR UPDATE", productID); err != nil {
		return
	}
	// a sale being saved ends first
	if _, err = execute(ctx, tx, ctxt, "SELECT 1 FROM branch_products t WHERE t.product_id = $1 ORDER BY t.id FOR UPDATE", productID); err != nil {
		return
	}
	if hasStock, err = queryValue[bool](ctx, tx, ctxt, "SELECT EXISTS(SELECT 1 FROM branch_products t WHERE t.product_id = $1 AND t.stock <> 0)", productID); err != nil {
		return
	}
	usedIn, err = queryValue[string](ctx, tx, ctxt, `SELECT COALESCE((
		SELECT t.name
		FROM products t
		JOIN products p ON p.store_id = t.store_id
		WHERE p.id = $1
			AND t.deleted_at IS NULL
			AND t.ingredients @> JSONB_BUILD_ARRAY(JSONB_BUILD_OBJECT('product_id', p.id))
		LIMIT 1
	), '')`, productID)
	return
}

func (q *productRepository) SetHasVariants(ctx context.Context, tx pgx.Tx, updatedAt time.Time, productIDs ...uuid.UUID) error {
	ctxt := "ProductRepository-SetHasVariants"
	_, err := execute(ctx, tx, ctxt, `UPDATE products t SET
		has_variants = NOT t.has_variants
		, updated_at = $2
		, updated_by = $3
	WHERE t.id = ANY($1)
		AND t.has_variants <> EXISTS(SELECT 1 FROM products v WHERE v.parent_id = t.id AND v.deleted_at IS NULL)`, productIDs, updatedAt, by(ctx))
	return err
}

func (q *productRepository) UpdateInherited(ctx context.Context, tx pgx.Tx, parentID, branchID uuid.UUID, updatedAt time.Time) error {
	ctxt := "ProductRepository-UpdateInherited"
	if _, err := execute(ctx, tx, ctxt, `UPDATE products t SET
		(name, item_type, category_id, unit, tax_id, track_stock, weight_grams, track_imei, ingredients, description, image_url, updated_at, updated_by)
			= (p.name, p.item_type, p.category_id, p.unit, p.tax_id, p.track_stock, p.weight_grams, p.track_imei, p.ingredients, p.description, p.image_url, $2, $3)
	FROM products p
	WHERE p.id = $1
		AND t.parent_id = p.id
		AND t.deleted_at IS NULL
		AND (t.name, t.item_type, t.category_id, t.unit, t.tax_id, t.track_stock, t.weight_grams, t.track_imei, t.ingredients, t.description, t.image_url)
			IS DISTINCT FROM (p.name, p.item_type, p.category_id, p.unit, p.tax_id, p.track_stock, p.weight_grams, p.track_imei, p.ingredients, p.description, p.image_url)`, parentID, updatedAt, by(ctx)); err != nil {
		return err
	}
	_, err := execute(ctx, tx, ctxt, `UPDATE branch_products t SET
		(price_type, wholesale_prices, discount_type, discount_value, shelf_location, updated_at, updated_by)
			= (p.price_type, p.wholesale_prices, p.discount_type, p.discount_value, p.shelf_location, $3, $4)
	FROM branch_products p
	WHERE p.product_id = $1
		AND p.branch_id = $2
		AND t.branch_id = p.branch_id
		AND t.product_id IN (SELECT v.id FROM products v WHERE v.parent_id = $1 AND v.deleted_at IS NULL)
		AND (t.price_type, t.wholesale_prices, t.discount_type, t.discount_value, t.shelf_location)
			IS DISTINCT FROM (p.price_type, p.wholesale_prices, p.discount_type, p.discount_value, p.shelf_location)`, parentID, branchID, updatedAt, by(ctx))
	return err
}

func (q *productRepository) FindUsedVariants(ctx context.Context, tx pgx.Tx, productIDs ...uuid.UUID) ([]string, error) {
	ctxt := "ProductRepository-FindUsedVariants"
	return queryValue[[]string](ctx, tx, ctxt, `SELECT COALESCE(ARRAY_AGG(t.variant_name ORDER BY t.id), '{}')
	FROM products t
	WHERE t.id = ANY($1)
		AND (
			EXISTS(SELECT 1 FROM sale_items i WHERE i.product_id = t.id)
			OR EXISTS(SELECT 1 FROM stock_transfer_items i WHERE i.product_id = t.id)
			OR EXISTS(SELECT 1 FROM stock_opname_items i WHERE i.product_id = t.id)
			OR EXISTS(SELECT 1 FROM stock_movements i WHERE i.product_id = t.id AND i.reference <> $2)
			OR EXISTS(SELECT 1 FROM products i WHERE i.store_id = t.store_id AND i.deleted_at IS NULL AND i.ingredients @> JSONB_BUILD_ARRAY(JSONB_BUILD_OBJECT('product_id', t.id)))
		)`, productIDs, models.StockReferenceOpening)
}

func (q *productRepository) FindParents(ctx context.Context, tx pgx.Tx, productIDs ...uuid.UUID) ([]string, error) {
	ctxt := "ProductRepository-FindParents"
	return queryValue[[]string](ctx, tx, ctxt, "SELECT COALESCE(ARRAY_AGG(t.name ORDER BY t.name), '{}') FROM products t WHERE t.id = ANY($1) AND t.has_variants AND t.deleted_at IS NULL", productIDs)
}

func (q *productRepository) NextBarcode(ctx context.Context, tx pgx.Tx, storeID uuid.UUID) (string, error) {
	ctxt := "ProductRepository-NextBarcode"
	// products saved at the same time take their numbers one after the other
	if _, err := execute(ctx, tx, ctxt, "SELECT PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED('barcode' || $1::text, 0))", storeID.String()); err != nil {
		return "", err
	}
	// deleted products count too: their labels may still be on the shelf
	next, err := queryValue[int64](ctx, tx, ctxt, `SELECT COALESCE(MAX(SUBSTRING(t.barcode FROM 4 FOR 9)::bigint), 0) + 1
	FROM products t
	WHERE t.store_id = $1
		AND t.barcode ~ $2`, storeID, "^"+helper.StoreBarcodePrefix+"[0-9]{10}$")
	if err != nil {
		return "", err
	}
	return helper.EAN13(helper.StoreBarcodePrefix + helper.Sprintf("%09d", next)), nil
}
