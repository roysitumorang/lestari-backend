package router

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/migrations"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
	"github.com/roysitumorang/lestari-backend/services"
)

// brokenQueue is a queue whose brokers are away.
type brokenQueue struct{}

func (brokenQueue) Publish(context.Context, ...models.TopicPayload) error {
	return errors.New("no brokers")
}

func jobPool(t *testing.T) (context.Context, *pgxpool.Pool, uuid.UUID) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run integration tests")
	}
	ctx := context.Background()
	pool, err := config.CreateDbConnection(ctx, url, 0, "Asia/Jakarta", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = migrations.NewMigrator(pool).Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	repositories.SetDbWrite(pool)
	storeID, userID := uuid.NewV7(), uuid.NewV7()
	if _, err = pool.Exec(ctx, `WITH store AS (
		INSERT INTO stores (id, name, created_by, created_at, updated_by, updated_at) VALUES ($1, 'Jobs', $2, now(), $2, now())
	)
	INSERT INTO users (id, store_id, name, email, password_hash, role, created_by, created_at, updated_by, updated_at)
	VALUES ($2, $1, 'Jobs', $2::text || '@example.com', '-', 'owner', $2, now(), $2, now())`, storeID, userID); err != nil {
		t.Fatal(err)
	}
	return models.WithAuditor(ctx, &models.Auditor{UserID: userID, StoreID: storeID}), pool, storeID
}

type jobRow struct {
	status   string
	attempts int
	failure  *string
	wait     time.Duration
}

func readJob(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (row jobRow) {
	t.Helper()
	var runAt time.Time
	if err := pool.QueryRow(context.Background(), "SELECT status, attempts, error, run_at FROM jobs WHERE id = $1", id).
		Scan(&row.status, &row.attempts, &row.failure, &runAt); err != nil {
		t.Fatal(err)
	}
	row.wait = time.Until(runAt)
	return
}

// TestIntegrationJobs covers one run, the retries, a stopped server and a queue that is away.
func TestIntegrationJobs(t *testing.T) {
	ctx, pool, storeID := jobPool(t)
	repository := repositories.NewJobRepository(pool, pool)
	q := services.NewJobService(repository, nil)
	var runs atomic.Int32
	q.Handle("ok", func(context.Context, pgx.Tx, *models.Job) (any, error) {
		runs.Add(1)
		return map[string]int{"n": 1}, nil
	})
	q.Handle("bad", func(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error) {
		// rolled back with the failure
		if _, err := tx.Exec(ctx, "UPDATE stores SET name = 'changed' WHERE id = $1", job.StoreID); err != nil {
			return nil, err
		}
		return nil, errors.New("broken")
	})
	q.Handle("panic", func(context.Context, pgx.Tx, *models.Job) (any, error) { panic("oops") })
	start := func(kind string) uuid.UUID {
		t.Helper()
		response, err := q.StartJob(ctx, &models.Job{StoreID: storeID, Kind: kind, CreatedAt: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		return response.JobID
	}

	// done once, also when the queue hands it out again
	id := start("ok")
	for range 2 {
		if _, err := q.RunJob(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if row := readJob(t, pool, id); row.status != models.JobStatusCompleted || row.attempts != 1 || runs.Load() != 1 {
		t.Errorf("done: %+v, %d runs", row, runs.Load())
	}

	// JobMaxAttempts attempts, the wait growing, then failed; nothing of it stays in the database
	for _, kind := range []string{"bad", "panic", "unknown"} {
		id = start(kind)
		for attempts := 1; attempts <= models.JobMaxAttempts; attempts++ {
			n, err := q.RunJob(ctx, id)
			row := readJob(t, pool, id)
			if err == nil || n != attempts || row.attempts != attempts || row.failure == nil {
				t.Fatalf("%s attempt %d: %d, %v, %+v", kind, attempts, n, err, row)
			}
			if attempts == models.JobMaxAttempts {
				if row.status != models.JobStatusFailed {
					t.Errorf("%s: %+v", kind, row)
				}
			} else if delay := models.JobRetryDelay(attempts); row.status != models.JobStatusQueued || row.wait > delay || row.wait < delay-5*time.Second {
				t.Errorf("%s attempt %d: %+v", kind, attempts, row)
			}
		}
	}
	var name string
	if err := pool.QueryRow(ctx, "SELECT name FROM stores WHERE id = $1", storeID).Scan(&name); err != nil || name != "Jobs" {
		t.Errorf("a failed job left its changes: %s %v", name, err)
	}

	// a running job is left alone until its lock is too old
	id = start("ok")
	now := time.Now()
	if job, err := repository.ClaimJob(ctx, id, now, now.Add(-models.JobLockTimeout)); err != nil || job == nil {
		t.Fatal(job, err)
	}
	if n, err := q.RunJob(ctx, id); !errors.Is(err, models.ErrJobRunning) || n != 0 {
		t.Errorf("running: %d %v", n, err)
	}
	if err := repository.RenewLock(ctx, id, now.Add(-models.JobLockTimeout-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := q.RunJob(ctx, id); err != nil {
		t.Errorf("stuck: %v", err)
	}
	if row := readJob(t, pool, id); row.status != models.JobStatusCompleted || row.attempts != 2 {
		t.Errorf("stuck: %+v", row)
	}

	// the worker of the driver postgres: a new job and a stuck one
	stuck := start("ok")
	if _, err := pool.Exec(ctx, "UPDATE jobs SET status = 'running', attempts = 1, locked_at = now() - interval '1 hour' WHERE id = $1", stuck); err != nil {
		t.Fatal(err)
	}
	stop, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- q.Consume(stop, ctx) }()
	id = start("ok")
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if readJob(t, pool, id).status == models.JobStatusCompleted && readJob(t, pool, stuck).status == models.JobStatusCompleted {
			break
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if a, b := readJob(t, pool, id), readJob(t, pool, stuck); a.status != models.JobStatusCompleted || b.status != models.JobStatusCompleted {
		t.Errorf("consumed: %+v %+v", a, b)
	}

	// without brokers the request fails and the job doesn't stay queued
	broken := services.NewJobService(repository, brokenQueue{})
	if _, err := broken.StartJob(ctx, &models.Job{StoreID: storeID, Kind: "ok", CreatedAt: time.Now()}); err == nil {
		t.Error("a job that could not be queued was accepted")
	}
	var queued int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE store_id = $1 AND status IN ('queued', 'running')", storeID).Scan(&queued); err != nil || queued != 0 {
		t.Errorf("%d jobs left, %v", queued, err)
	}
}
