package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271254116742320,
		Description: "create jobs",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE jobs (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, kind text NOT NULL
					, status text NOT NULL DEFAULT 'queued'
					, payload jsonb NOT NULL DEFAULT '{}'
					, result jsonb
					, error text
					, attempts integer NOT NULL DEFAULT 0
					-- when to run it, next time after a failure
					, run_at timestamptz NOT NULL
					-- renewed while it runs; an old one means its server stopped
					, locked_at timestamptz
					, finished_at timestamptz
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
				)`,
				// due jobs, in order
				"CREATE INDEX jobs_run_at_idx ON jobs (run_at) WHERE status = 'queued'",
				"CREATE INDEX jobs_locked_at_idx ON jobs (locked_at) WHERE status = 'running'",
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
			if _, err = tx.Exec(ctx, "DROP TABLE jobs"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
