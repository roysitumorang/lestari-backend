package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271260116742320,
		Description: "create products",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE products (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, name text NOT NULL
					-- a variant is a product of its own under a parent, whose name and other shared attributes it copies
					, parent_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE CASCADE
					, variant_name text
					-- a parent is not sold and has no stock: its variants are and have
					, has_variants boolean NOT NULL DEFAULT false
					, item_type text NOT NULL DEFAULT 'product'
					, sku text NOT NULL
					, barcode text
					, category_id UUID REFERENCES categories (id) ON UPDATE CASCADE ON DELETE SET NULL
					, unit text
					, tax_id UUID REFERENCES taxes (id) ON UPDATE CASCADE ON DELETE SET NULL
					, track_stock boolean NOT NULL DEFAULT true
					, weight_grams numeric(12,2)
					, track_imei boolean NOT NULL DEFAULT false
					-- a recipe: [{product_id, quantity}]; selling the product takes the stock of its ingredients
					, ingredients jsonb NOT NULL DEFAULT '[]'
					, description text
					, image_url text
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT products_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
					, CONSTRAINT products_check_parent_id_variant_name CHECK ((parent_id IS NULL) = (variant_name IS NULL))
					, CONSTRAINT products_check_parent_id_has_variants CHECK (parent_id IS NULL OR NOT has_variants)
				)`,
				"CREATE UNIQUE INDEX products_unique_store_id_sku_idx ON products (store_id, lower(sku)) WHERE deleted_at IS NULL",
				"CREATE UNIQUE INDEX products_unique_parent_id_variant_name_idx ON products (parent_id, lower(variant_name)) WHERE deleted_at IS NULL",
				// a scanned code finds one product
				"CREATE UNIQUE INDEX products_unique_store_id_barcode_idx ON products (store_id, barcode) WHERE deleted_at IS NULL",
				"CREATE INDEX products_store_id_category_id_idx ON products (store_id, category_id)",
			} {
				if _, err = tx.Exec(ctx, query); err != nil {
					helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
					return
				}
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE products"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
