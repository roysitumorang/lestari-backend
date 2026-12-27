package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271268116742320,
		Description: "create fees",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				`CREATE TABLE fees (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, branch_id UUID NOT NULL REFERENCES branches (id) ON UPDATE CASCADE ON DELETE CASCADE
					, name text NOT NULL
					, amount_type text NOT NULL DEFAULT 'amount'
					, amount numeric(18,2) NOT NULL
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
					, updated_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, updated_at timestamptz NOT NULL
					, deleted_by UUID REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, deleted_at timestamptz
					, deletion_reason text
					-- a deleted row says who deleted it, when and why
					, CONSTRAINT fees_check_deleted CHECK (NUM_NONNULLS(deleted_by, deleted_at, NULLIF(TRIM(deletion_reason), '')) IN (0, 3))
				)`,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(ctx, "DROP TABLE fees"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
