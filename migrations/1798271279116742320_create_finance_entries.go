package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271279116742320,
		Description: "create finance entries",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE finance_entries (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					-- set for an expense of a shift, which only changes in its shift
					, shift_id UUID REFERENCES shifts (id) ON UPDATE CASCADE ON DELETE SET NULL
					, entry_date date NOT NULL
					, type text NOT NULL CHECK (type IN ('income', 'expense'))
					, category text NOT NULL
					, amount numeric(18,2) NOT NULL
					, payment_method text
					, cash_drawer_id UUID REFERENCES cash_drawers (id) ON UPDATE CASCADE ON DELETE SET NULL
					, description text
					, attachment_url text
					, created_at timestamptz NOT NULL DEFAULT now()
					, updated_at timestamptz NOT NULL DEFAULT now()
				)`,
				"CREATE INDEX finance_entries_shift_id_idx ON finance_entries (shift_id) WHERE shift_id IS NOT NULL",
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
			if _, err = tx.Exec(ctx, "DROP TABLE finance_entries"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
