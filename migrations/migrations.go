// Package migrations changes the database schema, one file per version and one version per table.
package migrations

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/helper"
)

type Migrator struct {
	dbWrite *pgxpool.Pool
}

// Migration is one step of the schema. Up is a Go function, because some steps change data in ways SQL alone can't.
type Migration struct {
	// Version is the time the file was created, in nanoseconds since 1970. It is a fixed number, because the
	// database remembers it.
	Version int64
	// Description says what the step does. The name of the file has it too.
	Description string
	Up          func(ctx context.Context, tx pgx.Tx) error
	// Down undoes Up. It runs when Up fails, for databases such as MariaDB, which commit every change of a table at
	// once. PostgreSQL rolls the transaction back anyway, and refuses Down in the failed one.
	Down func(ctx context.Context, tx pgx.Tx) error
}

// Migrations holds the steps. Every file adds its own.
var Migrations []Migration

// Status says whether a migration ran.
type Status struct {
	Version     int64
	Description string
	IsUp        bool `db:"-"`
	HasFile     bool `db:"-"` // false when it ran, but this version of the backend doesn't have it
}

// ErrOldDatabase is returned for a database made before the migrations had descriptions (Lestari 1.0.0). Nothing in it is
// changed.
var ErrOldDatabase = errors.New("this database was made by an older version of Lestari and cannot be upgraded: create a new, empty database and set DB_WRITE_URL to it")

// lockID makes servers that start together migrate one after the other
const lockID int64 = 7_305_813_212

func NewMigrator(
	dbWrite *pgxpool.Pool,
) *Migrator {
	return &Migrator{
		dbWrite: dbWrite,
	}
}

// Migrate runs the migrations that didn't run yet in version order, also those older than the last one that ran. They
// share one transaction: when one fails, none is applied.
func (m *Migrator) Migrate(ctx context.Context) error {
	ctxt := "Migrator-Migrate"
	tx, err := m.dbWrite.Begin(ctx)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrBegin")
		return err
	}
	defer func(ctx context.Context) {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrRollback")
		}
	}(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockID); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
		return err
	}
	if err = checkOldDatabase(ctx, tx); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCheckOldDatabase")
		return err
	}
	if _, err = tx.Exec(
		ctx,
		`CREATE TABLE IF NOT EXISTS migrations (
			version bigint NOT NULL PRIMARY KEY
			, description text NOT NULL
			, migrated_at bigint NOT NULL
		)`,
	); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
		return err
	}
	rows, err := tx.Query(ctx, `SELECT version FROM migrations`)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrQuery")
		return err
	}
	done, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCollectRows")
		return err
	}
	for _, migration := range sorted() {
		if slices.Contains(done, migration.Version) {
			continue
		}
		if err = migration.Up(ctx, tx); err != nil {
			err = fmt.Errorf("migration %d (%s): %w", migration.Version, migration.Description, err)
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrUp")
			if errDown := migration.Down(ctx, tx); errDown != nil {
				helper.Capture(ctx, slog.LevelError, errDown, ctxt, "ErrDown")
			}
			return err
		}
		if _, err = tx.Exec(
			ctx,
			`INSERT INTO migrations (version, description, migrated_at) VALUES ($1, $2, $3)`,
			migration.Version,
			migration.Description,
			time.Now().UnixNano(),
		); err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			return err
		}
		helper.Log(ctx, slog.LevelInfo, helper.Sprintf("migration %d (%s) ran", migration.Version, migration.Description), ctxt, "")
	}
	if err = tx.Commit(ctx); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCommit")
		return err
	}
	return nil
}

// FindStatuses returns every migration in version order, and whether it ran. It changes nothing.
func (m *Migrator) FindStatuses(ctx context.Context) ([]Status, error) {
	ctxt := "Migrator-FindStatuses"
	var response []Status
	for _, migration := range sorted() {
		response = append(response, Status{
			Version:     migration.Version,
			Description: migration.Description,
			HasFile:     true,
		})
	}
	if err := checkOldDatabase(ctx, m.dbWrite); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCheckOldDatabase")
		return nil, err
	}
	var hasTable bool
	if err := m.dbWrite.QueryRow(ctx, `SELECT to_regclass('migrations') IS NOT NULL`).Scan(&hasTable); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrScan")
		return nil, err
	}
	if !hasTable {
		return response, nil
	}
	rows, err := m.dbWrite.Query(ctx, `SELECT version, description FROM migrations`)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrQuery")
		return nil, err
	}
	done, err := pgx.CollectRows(rows, pgx.RowToStructByName[Status])
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCollectRows")
		return nil, err
	}
	for _, status := range done {
		status.IsUp = true
		i := slices.IndexFunc(response, func(s Status) bool { return s.Version == status.Version })
		if i < 0 {
			response = append(response, status)
			continue
		}
		response[i].IsUp = true
	}
	slices.SortFunc(response, func(a, b Status) int { return cmp.Compare(a.Version, b.Version) })
	return response, nil
}

// checkOldDatabase returns ErrOldDatabase when the table of the migrations that ran has no descriptions.
func checkOldDatabase(ctx context.Context, db interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) error {
	var isOld bool
	if err := db.QueryRow(
		ctx,
		`SELECT to_regclass('schema_migrations') IS NOT NULL
			OR to_regclass('migrations') IS NOT NULL AND NOT EXISTS (
				SELECT 1
				FROM pg_attribute
				WHERE attrelid = to_regclass('migrations')
					AND attname = 'description'
			)`,
	).Scan(&isOld); err != nil {
		return err
	}
	if isOld {
		return ErrOldDatabase
	}
	return nil
}

// CreateMigrationFile writes an empty migration to the migrations folder and returns its path. The name says what the
// migration does, such as add_language_to_users.
func CreateMigrationFile(name string) (string, error) {
	slug := slugify(name)
	if slug == "" {
		return "", errors.New("a migration needs a name, such as: make migration name=add_language_to_users")
	}
	if strings.HasSuffix("_"+slug, "_test") {
		return "", errors.New("the name can't end in test, because Go leaves files that end in _test.go out of the binary")
	}
	version := time.Now().UnixNano()
	path := fmt.Sprintf("migrations/%d_%s.go", version, slug)
	content := fmt.Sprintf(
		`package migrations

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
)

func init() {
	Migrations = append(Migrations, Migration{
		Version:     %d,
		Description: %q,
		Up: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Up"
			if _, err = tx.Exec(
				ctx,
				%s,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
		Down: func(ctx context.Context, tx pgx.Tx) (err error) {
			ctxt := "Migration-Down"
			if _, err = tx.Exec(
				ctx,
				%s,
			); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrExec")
			}
			return
		},
	})
}
`,
		version,
		strings.ReplaceAll(slug, "_", " "),
		"``",
		"``",
	)
	return path, os.WriteFile(path, []byte(content), 0o600)
}

// sorted returns the migrations in version order
func sorted() []Migration {
	return slices.SortedFunc(slices.Values(Migrations), func(a, b Migration) int {
		return cmp.Compare(a.Version, b.Version)
	})
}

// slugify returns the lowercase words of a description, joined by underscores
func slugify(description string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(description), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), "_")
}
