package router

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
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

// fakeQueue is a queue whose brokers can be away, or crash after storing a job but before confirming it.
type fakeQueue struct {
	mu          sync.Mutex
	away        bool
	unconfirmed bool
	calls       int
	stored      []uuid.UUID
}

func (q *fakeQueue) Publish(_ context.Context, request ...models.TopicPayload) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls++
	if q.away {
		return errors.New("no brokers")
	}
	for _, message := range request {
		q.stored = append(q.stored, message.ID)
	}
	if q.unconfirmed {
		q.unconfirmed = false
		return errors.New("the brokers went away")
	}
	return nil
}

func (q *fakeQueue) set(away, unconfirmed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.away, q.unconfirmed = away, unconfirmed
}

// count tells how often the brokers stored a job.
func (q *fakeQueue) count(id uuid.UUID) (n int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, stored := range q.stored {
		if stored == id {
			n++
		}
	}
	return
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
	job, err := repository.ClaimJob(ctx, id, now, now.Add(-models.JobLockTimeout))
	if err != nil || job == nil {
		t.Fatal(job, err)
	}
	if n, err := q.RunJob(ctx, id); !errors.Is(err, models.ErrJobRunning) || n != 0 {
		t.Errorf("running: %d %v", n, err)
	}
	if err := repository.RenewLock(ctx, job, now.Add(-models.JobLockTimeout-time.Second)); err != nil {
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
}

// eventually waits until done answers true.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("not in time: %s", what)
}

// TestIntegrationJobOutbox covers brokers that crash: every job is published once they are back, and runs once.
func TestIntegrationJobOutbox(t *testing.T) {
	ctx, pool, storeID := jobPool(t)
	// jobs left by other tests would be published too
	if _, err := pool.Exec(ctx, "DELETE FROM jobs"); err != nil {
		t.Fatal(err)
	}
	repository := repositories.NewJobRepository(pool, pool)
	queue := &fakeQueue{away: true}
	q := services.NewJobService(repository, queue)
	var runs atomic.Int32
	q.Handle("ok", func(context.Context, pgx.Tx, *models.Job) (any, error) {
		runs.Add(1)
		return nil, nil
	})
	q.Handle("bad", func(context.Context, pgx.Tx, *models.Job) (any, error) { return nil, errors.New("broken") })
	start := func(kind string) uuid.UUID {
		t.Helper()
		at := time.Now()
		response, err := q.StartJob(ctx, &models.Job{StoreID: storeID, Kind: kind, CreatedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		if took := time.Since(at); took > 2*time.Second {
			t.Errorf("the request waited %s for the brokers", took)
		}
		return response.JobID
	}
	published := func(id uuid.UUID) (ok bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, "SELECT published_at IS NOT NULL FROM jobs WHERE id = $1", id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return
	}
	set := func(id uuid.UUID, assignments string) {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE jobs SET "+assignments+" WHERE id = $1", id); err != nil {
			t.Fatal(err)
		}
	}
	relay := func() (stop func()) {
		c, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- q.Relay(c) }()
		return func() {
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}

	// started without brokers: accepted, kept, and still there after the server restarts
	var ids []uuid.UUID
	for range models.JobBatchSize + 2 {
		ids = append(ids, start("ok"))
	}
	stop := relay()
	eventually(t, "a try without brokers", func() bool { queue.mu.Lock(); defer queue.mu.Unlock(); return queue.calls > 0 })
	stop()
	for _, id := range ids {
		if row := readJob(t, pool, id); row.status != models.JobStatusQueued || published(id) {
			t.Fatalf("without brokers: %+v", row)
		}
	}
	// back: the first batch is stored but not confirmed, so it is published twice; every job, the oldest first
	queue.set(false, true)
	stop = relay()
	eventually(t, "all published", func() bool { return !slices.ContainsFunc(ids, func(id uuid.UUID) bool { return !published(id) }) })
	if n := queue.count(ids[0]); n != 2 {
		t.Errorf("unconfirmed: published %d times", n)
	}
	if last := len(ids) - 1; queue.count(ids[last]) != 1 || queue.stored[0] != ids[0] {
		t.Errorf("published: %v", queue.stored)
	}
	// each record runs its job; the second one does nothing
	for _, id := range queue.stored {
		if _, err := q.RunJob(ctx, id); err != nil {
			t.Error(err)
		}
	}
	if n := runs.Load(); int(n) != len(ids) {
		t.Errorf("%d jobs ran %d times", len(ids), n)
	}

	// a retry that never reached the brokers is published once it is due, not before
	id := start("bad")
	eventually(t, "published", func() bool { return published(id) })
	if _, err := q.RunJob(ctx, id); err == nil {
		t.Error("a failing job succeeded")
	}
	time.Sleep(2 * models.JobPollInterval)
	if n := queue.count(id); n != 1 || published(id) {
		t.Errorf("waiting retry: published %d times", n)
	}
	set(id, "run_at = now()")
	eventually(t, "the retry published", func() bool { return published(id) })
	// one that did reach them isn't
	if _, err := q.RunJob(ctx, id); err == nil {
		t.Error("a failing job succeeded")
	}
	q.RetryPublished(ctx, id, 2)
	n := queue.count(id)
	set(id, "run_at = now()")
	time.Sleep(2 * models.JobPollInterval)
	if queue.count(id) != n {
		t.Error("a retry the brokers have was published again")
	}

	// confirmed, then lost by the brokers
	set(id, "run_at = now() - interval '1 hour', published_at = now() - interval '1 hour'")
	eventually(t, "the lost job published again", func() bool { return queue.count(id) == n+1 })
	stop()

	// the job of a server that stopped is due and published again
	id = start("ok")
	set(id, "status = 'running', attempts = 1, locked_at = now() - interval '1 hour', published_at = now() - interval '1 hour'")
	stop = relay()
	eventually(t, "the job of a stopped server published", func() bool { return queue.count(id) == 1 })
	stop()
}

// TestIntegrationJobTakenOver covers a server that is frozen during a job for longer than its lock lasts: another one
// runs the job, and what the first did is rolled back.
func TestIntegrationJobTakenOver(t *testing.T) {
	ctx, pool, storeID := jobPool(t)
	repository := repositories.NewJobRepository(pool, pool)
	q := services.NewJobService(repository, nil)
	var runs atomic.Int32
	frozen, wake := make(chan struct{}), make(chan struct{})
	add := func(ctx context.Context, tx pgx.Tx, job *models.Job, name string) error {
		_, err := tx.Exec(ctx, "INSERT INTO categories (store_id, name, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, now(), $3, now())", job.StoreID, name, job.CreatedBy)
		return err
	}
	q.Handle("slow", func(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error) {
		if runs.Add(1) == 1 {
			close(frozen)
			<-wake
			return nil, add(ctx, tx, job, "first")
		}
		return nil, add(ctx, tx, job, "second")
	})
	response, err := q.StartJob(ctx, &models.Job{StoreID: storeID, Kind: "slow", CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan error, 1)
	go func() {
		_, err := q.RunJob(ctx, response.JobID)
		first <- err
	}()
	<-frozen
	if _, err = pool.Exec(ctx, "UPDATE jobs SET locked_at = now() - interval '1 hour' WHERE id = $1", response.JobID); err != nil {
		t.Fatal(err)
	}
	if _, err = q.RunJob(ctx, response.JobID); err != nil {
		t.Fatal(err)
	}
	close(wake)
	if err = <-first; !errors.Is(err, models.ErrJobLost) {
		t.Errorf("the frozen server: %v", err)
	}
	var names []string
	if err = pool.QueryRow(ctx, "SELECT array_agg(name) FROM categories WHERE store_id = $1", storeID).Scan(&names); err != nil || !slices.Equal(names, []string{"second"}) {
		t.Errorf("changes kept: %v %v", names, err)
	}
	if row := readJob(t, pool, response.JobID); row.status != models.JobStatusCompleted || row.attempts != 2 || row.failure != nil {
		t.Errorf("taken over: %+v", row)
	}
}
