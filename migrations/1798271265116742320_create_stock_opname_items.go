package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271265116742320,
		Description: "create stock opname items",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE stock_opname_items (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, opname_id UUID NOT NULL REFERENCES stock_opnames (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE SET NULL
					, product_name text NOT NULL
					, system_stock numeric(18,3) NOT NULL
					, physical_stock numeric(18,3) NOT NULL
					, unit_cost numeric(18,2) NOT NULL DEFAULT 0
					, note text
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE stock_opname_items"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
