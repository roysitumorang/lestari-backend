package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271261116742320,
		Description: "create branch products",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			// The price, cost and stock of a product in one branch. Every branch has a row for every product.
			for _, query := range []string{
				`CREATE TABLE branch_products (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID NOT NULL REFERENCES products (id) ON UPDATE CASCADE ON DELETE CASCADE
					, selling_price numeric(18,2) NOT NULL DEFAULT 0
					, purchase_price numeric(18,2) NOT NULL DEFAULT 0
					, price_type text NOT NULL DEFAULT 'single'
					, discount_type text
					, discount_value numeric(18,2)
					-- [{min_quantity, price}]
					, wholesale_prices jsonb NOT NULL DEFAULT '[]'
					, units jsonb NOT NULL DEFAULT '[]'
					, stock numeric(18,3) NOT NULL DEFAULT 0
					, minimum_stock numeric(18,3)
					, shelf_location text
					, is_available boolean NOT NULL DEFAULT true
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT branch_products_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
					, CONSTRAINT branch_products_unique_branch_id_product_id UNIQUE (branch_id, product_id)
				)`,
				"CREATE INDEX branch_products_product_id_idx ON branch_products (product_id)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE branch_products"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
