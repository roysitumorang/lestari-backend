package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271277116742320,
		Description: "create returns",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE returns (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					-- the shift whose drawer paid the refund
					, shift_id UUID REFERENCES shifts (id) ON UPDATE CASCADE ON DELETE SET NULL
					, kind text NOT NULL CHECK (kind IN ('sale', 'purchase'))
					, return_number text NOT NULL
					, sale_id UUID REFERENCES sales (id) ON UPDATE CASCADE ON DELETE SET NULL
					, purchase_id UUID REFERENCES purchases (id) ON UPDATE CASCADE ON DELETE SET NULL
					, refund_method text
					, refund_amount numeric(18,2) NOT NULL DEFAULT 0
					, reason text
					, cashier_name text NOT NULL DEFAULT ''
					, created_at timestamptz NOT NULL DEFAULT now()
				)`,
				"CREATE INDEX returns_shift_id_idx ON returns (shift_id) WHERE shift_id IS NOT NULL",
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
			if _, err = tx.Exec(ctx, "DROP TABLE returns"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
