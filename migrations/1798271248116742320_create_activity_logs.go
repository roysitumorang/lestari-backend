package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     1798271248116742320,
		Description: "create activity logs",
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			for _, query := range []string{
				`CREATE TABLE activity_logs (
					id UUID NOT NULL PRIMARY KEY DEFAULT uuidv7()
					, store_id UUID NOT NULL REFERENCES stores (id) ON UPDATE CASCADE ON DELETE CASCADE
					, action text NOT NULL
					-- what was changed: a table, its row, and {column: [old, new]}
					, entity text
					, entity_id UUID
					, changes jsonb NOT NULL DEFAULT '{}'
					, reason text
					, description text NOT NULL DEFAULT ''
					, ip_address text NOT NULL DEFAULT ''
					, user_agent text NOT NULL DEFAULT ''
					-- the values of the {placeholders} in description, which is English and translated when read
					, params jsonb NOT NULL DEFAULT '{}'
					, created_by UUID NOT NULL REFERENCES users (id) ON UPDATE CASCADE ON DELETE RESTRICT
					, created_at timestamptz NOT NULL
				)`,
				"CREATE INDEX activity_logs_created_by_created_at_idx ON activity_logs (created_by, created_at DESC)",
				"CREATE INDEX activity_logs_entity_id_created_at_idx ON activity_logs (entity_id, created_at DESC) WHERE entity_id IS NOT NULL",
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
			if _, err = tx.Exec(ctx, "DROP TABLE activity_logs"); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
