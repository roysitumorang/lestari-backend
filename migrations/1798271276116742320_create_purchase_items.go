package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271276116742320,
		Description: "create purchase items",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE purchase_items (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, purchase_id UUID NOT NULL REFERENCES purchases (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE SET NULL
					, product_name text NOT NULL
					, quantity numeric(18,3) NOT NULL
					, unit text
					, unit_cost numeric(18,2) NOT NULL
					, discount_amount numeric(18,2) NOT NULL DEFAULT 0
					, subtotal numeric(18,2) NOT NULL
				)`,
				"CREATE INDEX purchase_items_purchase_id_idx ON purchase_items (purchase_id)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE purchase_items"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
