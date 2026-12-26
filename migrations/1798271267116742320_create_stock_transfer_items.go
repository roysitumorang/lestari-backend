package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271267116742320,
		Description: "create stock transfer items",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE stock_transfer_items (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, transfer_id UUID NOT NULL REFERENCES stock_transfers (id) ON UPDATE CASCADE ON DELETE CASCADE
					, product_id UUID REFERENCES products (id) ON UPDATE CASCADE ON DELETE SET NULL
					, product_name text NOT NULL
					, sku text
					, quantity numeric(18,3) NOT NULL
					, received_quantity numeric(18,3)
					, note text
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE stock_transfer_items"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
