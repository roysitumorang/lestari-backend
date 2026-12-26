package migrations

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// 0005_shop
//
// Fits the schema to a shop run by an owner and cashiers:
//   - one product list per store (products, categories, taxes, discounts) with the prices, cost and stock of each
//     branch in branch_products; product_details reads both together;
//   - sales and purchases are always paid in full: customers, suppliers, debts, points, promotions, commissions,
//     attendance and support access are deleted for good. The names of customers and suppliers stay in the notes of
//     their sales and purchases.
//
// Copies of a product in several branches (made by "copy products" or a transfer, or with the same SKU and name)
// become one product; every branch keeps its own price and stock, and stock movements still add up.
func init() {
	Migrations[1798262400000000000] = func(ctx context.Context, tx pgx.Tx) (err error) {
		_, err = tx.Exec(ctx, `-- ---------- sales and purchases without customers, suppliers, credit, points and promotions
UPDATE sales s SET note = CONCAT_WS(' · ', NULLIF(s.note, ''), c.name) FROM customers c WHERE c.id = s.customer_id;
UPDATE purchases p SET note = CONCAT_WS(' · ', NULLIF(p.note, ''), s.name) FROM suppliers s WHERE s.id = p.supplier_id;
UPDATE sales SET paid_amount = grand_total WHERE paid_amount <> grand_total;
UPDATE sale_items SET discount_amount = discount_amount + promotion_discount WHERE promotion_discount <> 0;
ALTER TABLE sales
	DROP COLUMN customer_id
	, DROP COLUMN customer_type
	, DROP COLUMN payment_type
	, DROP COLUMN status
	, DROP COLUMN due_date
	, DROP COLUMN commission_total
	, DROP COLUMN points_earned
	, DROP COLUMN points_redeemed
	, DROP COLUMN promotion_id;
ALTER TABLE sale_items
	DROP COLUMN points_earned
	, DROP COLUMN points_redeemed
	, DROP COLUMN promotion_id
	, DROP COLUMN promotion_discount;
ALTER TABLE purchases
	DROP COLUMN supplier_id
	, DROP COLUMN payment_type
	, DROP COLUMN due_date
	, DROP COLUMN paid_amount
	, DROP COLUMN status;
DROP TABLE debt_payments, debts, point_ledger, customers, customer_types, suppliers, promotions, commissions
	, staff_attendances, help_accesses;

-- ---------- owner and cashier
UPDATE users SET role = 'cashier' WHERE role NOT IN ('owner', 'cashier');
ALTER TABLE users DROP COLUMN permissions;
DELETE FROM settings WHERE key = 'points';
UPDATE settings SET value = value - 'show_customer_address' - 'show_points' WHERE key = 'receipt' AND value ?| ARRAY['show_customer_address', 'show_points'];
UPDATE notifications SET link_route = NULL
WHERE link_route IN ('customers', 'customer-types', 'suppliers', 'promotions', 'points', 'commissions', 'payables', 'receivables', 'attendance', 'help-access');

-- ---------- shared lists: categories, taxes and discounts belong to the store
ALTER TABLE categories ADD COLUMN store_id UUID REFERENCES stores(id) ON DELETE CASCADE;
ALTER TABLE taxes ADD COLUMN store_id UUID REFERENCES stores(id) ON DELETE CASCADE;
ALTER TABLE discounts ADD COLUMN store_id UUID REFERENCES stores(id) ON DELETE CASCADE;
UPDATE categories t SET store_id = b.store_id FROM branches b WHERE b.id = t.branch_id;
UPDATE taxes t SET store_id = b.store_id FROM branches b WHERE b.id = t.branch_id;
UPDATE discounts t SET store_id = b.store_id FROM branches b WHERE b.id = t.branch_id;

-- the same name in another branch is the same category; the head office's row stays
CREATE TEMP TABLE category_map ON COMMIT DROP AS
SELECT t.id, FIRST_VALUE(t.id) OVER (PARTITION BY t.store_id, LOWER(t.name) ORDER BY b.is_head_office DESC, t.id) AS kept
FROM categories t JOIN branches b ON b.id = t.branch_id;
CREATE TEMP TABLE tax_map ON COMMIT DROP AS
SELECT t.id, FIRST_VALUE(t.id) OVER (PARTITION BY t.store_id, LOWER(t.name), t.rate, t.is_inclusive ORDER BY b.is_head_office DESC, t.id) AS kept
FROM taxes t JOIN branches b ON b.id = t.branch_id;
UPDATE products p SET category_id = m.kept FROM category_map m WHERE m.id = p.category_id AND m.kept <> m.id;
UPDATE sale_items i SET category_id = m.kept FROM category_map m WHERE m.id = i.category_id AND m.kept <> m.id;
UPDATE products p SET tax_id = m.kept FROM tax_map m WHERE m.id = p.tax_id AND m.kept <> m.id;
UPDATE sales s SET tax_id = m.kept FROM tax_map m WHERE m.id = s.tax_id AND m.kept <> m.id;
DELETE FROM categories t USING category_map m WHERE m.id = t.id AND m.kept <> m.id;
DELETE FROM taxes t USING tax_map m WHERE m.id = t.id AND m.kept <> m.id;
DELETE FROM discounts t USING (
	SELECT d.id, FIRST_VALUE(d.id) OVER (PARTITION BY d.store_id, LOWER(d.name), d.type, d.value ORDER BY b.is_head_office DESC, d.id) AS kept
	FROM discounts d JOIN branches b ON b.id = d.branch_id
) m WHERE m.id = t.id AND m.kept <> m.id;
ALTER TABLE categories DROP COLUMN branch_id, ALTER COLUMN store_id SET NOT NULL;
ALTER TABLE taxes DROP COLUMN branch_id, ALTER COLUMN store_id SET NOT NULL;
ALTER TABLE discounts DROP COLUMN branch_id, ALTER COLUMN store_id SET NOT NULL;
CREATE INDEX ON categories (store_id);
CREATE INDEX ON taxes (store_id);
CREATE INDEX ON discounts (store_id);

-- ---------- one product per store, its prices and stock per branch
CREATE TABLE branch_products (
	id UUID PRIMARY KEY DEFAULT uuidv7()
	, branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE
	, product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE
	, selling_price NUMERIC(18,2) NOT NULL DEFAULT 0
	, purchase_price NUMERIC(18,2) NOT NULL DEFAULT 0
	, price_type TEXT NOT NULL DEFAULT 'single'
	, discount_type TEXT
	, discount_value NUMERIC(18,2)
	, wholesale_prices JSONB NOT NULL DEFAULT '[]'
	, units JSONB NOT NULL DEFAULT '[]'
	, variants JSONB NOT NULL DEFAULT '[]'
	, stock NUMERIC(18,3) NOT NULL DEFAULT 0
	, minimum_stock NUMERIC(18,3)
	, shelf_location TEXT
	, is_available BOOLEAN NOT NULL DEFAULT TRUE
	, created_at TIMESTAMPTZ NOT NULL
	, updated_at TIMESTAMPTZ NOT NULL
	, UNIQUE (branch_id, product_id)
);
CREATE INDEX ON branch_products (product_id);

ALTER TABLE products ADD COLUMN store_id UUID REFERENCES stores(id) ON DELETE CASCADE;
UPDATE products p SET store_id = b.store_id FROM branches b WHERE b.id = p.branch_id;

-- a copy follows its source, however many branches it went through; other products match by SKU and name
CREATE TEMP TABLE product_map ON COMMIT DROP AS
WITH RECURSIVE origin AS (
	SELECT p.id, p.id AS root, p.source_product_id AS next, 0 AS depth FROM products p
	UNION ALL
	SELECT o.id, s.id, s.source_product_id, o.depth + 1 FROM origin o JOIN products s ON s.id = o.next WHERE o.depth < 20
), roots AS (
	SELECT DISTINCT ON (o.id) o.id, o.root FROM origin o ORDER BY o.id, o.depth DESC
), keyed AS (
	SELECT p.id, p.store_id, p.branch_id, b.is_head_office
		, CASE WHEN p.deleted_at IS NOT NULL THEN p.id::text ELSE LOWER(r.sku) || E'\n' || LOWER(r.name) END AS key
	FROM products p
	JOIN branches b ON b.id = p.branch_id
	JOIN roots o ON o.id = p.id
	JOIN products r ON r.id = o.root
), ranked AS (
	SELECT k.*
		, FIRST_VALUE(k.id) OVER (PARTITION BY k.store_id, k.key ORDER BY k.is_head_office DESC, k.id) AS first_id
		, ROW_NUMBER() OVER (PARTITION BY k.branch_id, k.key ORDER BY k.id) AS n
	FROM keyed k
)
-- two products of one branch are never the same product
SELECT id, branch_id, CASE WHEN n = 1 THEN first_id ELSE id END AS kept FROM ranked;

INSERT INTO branch_products (branch_id, product_id, selling_price, purchase_price, price_type, discount_type, discount_value, wholesale_prices
	, units, variants, stock, minimum_stock, shelf_location, is_available, created_at, updated_at)
SELECT p.branch_id, m.kept, p.selling_price, p.purchase_price, CASE p.price_type WHEN 'wholesale' THEN 'wholesale' ELSE 'single' END, p.discount_type
	, p.discount_value, p.wholesale_prices, p.units, p.variants, p.stock, p.minimum_stock, p.shelf_location, p.is_available, p.created_at, p.updated_at
FROM products p JOIN product_map m ON m.id = p.id;

UPDATE stock_movements t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE stock_opname_items t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE stock_transfer_items t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE sale_items t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE purchase_items t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE return_items t SET product_id = m.kept FROM product_map m WHERE m.id = t.product_id AND m.kept <> m.id;
UPDATE products p SET ingredients = (
	SELECT JSONB_AGG(CASE WHEN m.kept IS NULL THEN x.item ELSE x.item || JSONB_BUILD_OBJECT('product_id', m.kept) END ORDER BY x.position)
	FROM JSONB_ARRAY_ELEMENTS(p.ingredients) WITH ORDINALITY x (item, position)
	LEFT JOIN product_map m ON m.id::text = x.item->>'product_id'
) WHERE JSONB_TYPEOF(p.ingredients) = 'array' AND p.ingredients <> '[]';
DELETE FROM products p USING product_map m WHERE m.id = p.id AND m.kept <> m.id;

-- different products that used the same SKU in two branches: the later one gets a suffix
UPDATE products p SET sku = p.sku || '-' || UPPER(RIGHT(p.id::text, 6))
FROM (
	SELECT x.id, ROW_NUMBER() OVER (PARTITION BY x.store_id, LOWER(x.sku) ORDER BY b.is_head_office DESC, x.id) AS n
	FROM products x JOIN branches b ON b.id = x.branch_id
	WHERE x.deleted_at IS NULL
) d WHERE d.id = p.id AND d.n > 1;

-- every branch has every product: without stock, at the price of the branch that had it
INSERT INTO branch_products (branch_id, product_id, selling_price, purchase_price, price_type, discount_type, discount_value, wholesale_prices
	, units, variants, minimum_stock, created_at, updated_at)
SELECT b.id, p.id, o.selling_price, o.purchase_price, o.price_type, o.discount_type, o.discount_value, o.wholesale_prices
	, o.units, o.variants, o.minimum_stock, o.created_at, o.updated_at
FROM products p
JOIN branch_products o ON o.product_id = p.id AND o.branch_id = p.branch_id
JOIN branches b ON b.store_id = p.store_id
ON CONFLICT (branch_id, product_id) DO NOTHING;

ALTER TABLE products
	DROP COLUMN branch_id
	, DROP COLUMN source_product_id
	, DROP COLUMN selling_price
	, DROP COLUMN purchase_price
	, DROP COLUMN price_type
	, DROP COLUMN discount_type
	, DROP COLUMN discount_value
	, DROP COLUMN wholesale_prices
	, DROP COLUMN customer_type_prices
	, DROP COLUMN stock
	, DROP COLUMN minimum_stock
	, DROP COLUMN shelf_location
	, DROP COLUMN units
	, DROP COLUMN variants
	, DROP COLUMN points_earned
	, DROP COLUMN points_to_redeem
	, DROP COLUMN is_available
	, ALTER COLUMN store_id SET NOT NULL;
CREATE UNIQUE INDEX products_sku_uq ON products (store_id, LOWER(sku)) WHERE deleted_at IS NULL;
CREATE INDEX ON products (store_id, category_id);

-- product_details is a product as one branch sells it
CREATE VIEW product_details AS
SELECT p.id
	, p.store_id
	, b.branch_id
	, b.id AS branch_product_id
	, p.name
	, p.item_type
	, p.sku
	, p.barcode
	, p.category_id
	, p.unit
	, b.selling_price
	, b.purchase_price
	, b.price_type
	, p.tax_id
	, b.discount_type
	, b.discount_value
	, b.wholesale_prices
	, p.track_stock
	, b.stock
	, b.minimum_stock
	, b.shelf_location
	, p.weight_grams
	, p.track_imei
	, b.units
	, b.variants
	, p.ingredients
	, b.is_available
	, p.description
	, p.image_url
	, p.deleted_at
	, p.created_at
	, GREATEST(p.updated_at, b.updated_at) AS updated_at
FROM products p
JOIN branch_products b ON b.product_id = p.id;`)
		return
	}
}
