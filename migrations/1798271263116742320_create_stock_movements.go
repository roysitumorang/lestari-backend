package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271263116742320,
		Description: "create stock movements",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE stock_movements (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID NOT NULL REFERENCES products (id) ON UPDATE CASCADE ON DELETE CASCADE
					, type text NOT NULL
					, reference text NOT NULL DEFAULT ''
					, quantity_change numeric(18,3) NOT NULL
					, stock_after numeric(18,3) NOT NULL
					, unit_cost numeric(18,2)
					, actor_id UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE SET NULL
					, actor_name text NOT NULL DEFAULT ''
					, note text
					, created_at timestamptz NOT NULL DEFAULT now()
				)`,
				"CREATE INDEX stock_movements_product_id_created_at_idx ON stock_movements (product_id, created_at DESC)",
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
			if _, err = tx.Exec(ctx, "DROP TABLE stock_movements"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
