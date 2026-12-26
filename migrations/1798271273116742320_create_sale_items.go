package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271273116742320,
		Description: "create sale items",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE sale_items (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, sale_id UUID NOT NULL REFERENCES sales (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE SET NULL
					, product_name text NOT NULL
					, variant_name text
					, category_id UUID
					, quantity numeric(18,3) NOT NULL
					, unit_price numeric(18,2) NOT NULL
					, unit_cost numeric(18,2) NOT NULL DEFAULT 0
					, discount_amount numeric(18,2) NOT NULL DEFAULT 0
					, subtotal numeric(18,2) NOT NULL
				)`,
				"CREATE INDEX sale_items_product_id_idx ON sale_items (product_id)",
				"CREATE INDEX sale_items_sale_id_idx ON sale_items (sale_id)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE sale_items"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
