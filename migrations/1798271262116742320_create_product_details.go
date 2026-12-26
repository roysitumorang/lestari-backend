package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271262116742320,
		Description: "create product details",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			// A product as one branch sells it.
			if _, err = tx.Exec(
				ctx,
				`CREATE VIEW product_details AS
				SELECT p.id
					, p.store_id
					, b.branch_id
					, b.id AS branch_product_id
					, p.parent_id
					, p.variant_name
					, p.has_variants
					, p.name
					, CONCAT_WS(' / ', p.name, p.variant_name) AS display_name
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
					, p.ingredients
					, b.is_available
					, p.description
					, p.image_url
					, p.deleted_at
					, p.created_at
					, GREATEST(p.updated_at, b.updated_at) AS updated_at
				FROM products p
				JOIN branch_products b ON b.product_id = p.id`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP VIEW product_details"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
