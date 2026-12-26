package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271278116742320,
		Description: "create return items",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE return_items (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, return_id UUID NOT NULL REFERENCES returns (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE SET NULL
					, product_name text NOT NULL
					, quantity numeric(18,3) NOT NULL
					, unit_price numeric(18,2) NOT NULL
					, subtotal numeric(18,2) NOT NULL
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE return_items"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
