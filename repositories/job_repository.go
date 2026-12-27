package repositories

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

// JobRepository stores background jobs. Its writes run outside request transactions: a job outlives the request that
// started it. Only FinishJob is part of the transaction of the job, so a job that is done is never run again.
type JobRepository interface {
	CreateJob(ctx context.Context, request *models.Job) (uuid.UUID, error)
	// ClaimJobs locks up to limit jobs due at now, earliest first, and counts the attempt; jobs another worker holds are
	// skipped.
	ClaimJobs(ctx context.Context, limit int, now time.Time) ([]*models.Job, error)
	// ClaimJob locks one job and counts the attempt. It returns no job when it is already done or gone, and
	// ErrJobRunning when a worker locked it after lockedBefore.
	ClaimJob(ctx context.Context, jobID uuid.UUID, now, lockedBefore time.Time) (*models.Job, error)
	// RenewLock keeps a running job locked.
	RenewLock(ctx context.Context, jobID uuid.UUID, now time.Time) error
	// ReleaseJobs unlocks claimed jobs that did not run (the worker is stopping), giving back their attempt.
	ReleaseJobs(ctx context.Context, jobIDs ...uuid.UUID) error
	// FinishJob stores the result of a completed job.
	FinishJob(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, result json.RawMessage, finishedAt time.Time) error
	// RetryJob unlocks the job to run again at runAt.
	RetryJob(ctx context.Context, jobID uuid.UUID, runAt time.Time, failure string) error
	// FailJob keeps the job as failed: it does not run again.
	FailJob(ctx context.Context, jobID uuid.UUID, failedAt time.Time, failure string) error
	// UnlockStuckJobs makes the running jobs locked before lockedBefore due again (their worker stopped), or failed when
	// they used up maxAttempts.
	UnlockStuckJobs(ctx context.Context, lockedBefore, now time.Time, maxAttempts int) (int64, error)
}

const jobColumns = `t.id
	, t.store_id
	, t.created_by
	, t.kind
	, t.payload
	, t.attempts
	, t.created_at`

type jobRepository struct {
	base
}

func NewJobRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) JobRepository {
	return &jobRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

func (q *jobRepository) CreateJob(ctx context.Context, request *models.Job) (uuid.UUID, error) {
	ctxt := "JobRepository-CreateJob"
	return queryValue[uuid.UUID](ctx, q.dbWrite, ctxt, `INSERT INTO jobs (
		store_id
		, kind
		, status
		, payload
		, run_at
		, created_at
		, created_by
	) VALUES ($1, $2, $3, $4::jsonb, $5, $5, $6)
	RETURNING id`, request.StoreID, request.Kind, models.JobStatusQueued, request.Payload, request.CreatedAt, by(ctx))
}

func (q *jobRepository) ClaimJobs(ctx context.Context, limit int, now time.Time) ([]*models.Job, error) {
	ctxt := "JobRepository-ClaimJobs"
	return queryRows[models.Job](ctx, q.dbWrite, ctxt, `UPDATE jobs t SET
		status = $1
		, locked_at = $2
		, attempts = t.attempts + 1
	WHERE t.id = ANY(ARRAY(
		SELECT j.id
		FROM jobs j
		WHERE j.status = $3
			AND j.run_at <= $2
		ORDER BY j.run_at, j.id
		LIMIT $4
		FOR UPDATE SKIP LOCKED
	))
	RETURNING `+jobColumns, models.JobStatusRunning, now, models.JobStatusQueued, limit)
}

func (q *jobRepository) ClaimJob(ctx context.Context, jobID uuid.UUID, now, lockedBefore time.Time) (*models.Job, error) {
	ctxt := "JobRepository-ClaimJob"
	response, err := queryRow[models.Job](ctx, q.dbWrite, ctxt, `UPDATE jobs t SET
		status = $2
		, locked_at = $3
		, attempts = t.attempts + 1
	WHERE t.id = $1
		AND (t.status = $4 OR t.status = $2 AND t.locked_at < $5)
	RETURNING `+jobColumns, jobID, models.JobStatusRunning, now, models.JobStatusQueued, lockedBefore)
	if !errors.Is(err, pgx.ErrNoRows) {
		return response, err
	}
	running, err := queryValue[bool](ctx, q.dbWrite, ctxt, "SELECT EXISTS(SELECT 1 FROM jobs t WHERE t.id = $1 AND t.status = $2)", jobID, models.JobStatusRunning)
	if err == nil && running {
		err = models.ErrJobRunning
	}
	return nil, err
}

func (q *jobRepository) RenewLock(ctx context.Context, jobID uuid.UUID, now time.Time) error {
	ctxt := "JobRepository-RenewLock"
	_, err := execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET locked_at = $2 WHERE id = $1 AND status = $3", jobID, now, models.JobStatusRunning)
	return err
}

func (q *jobRepository) ReleaseJobs(ctx context.Context, jobIDs ...uuid.UUID) error {
	ctxt := "JobRepository-ReleaseJobs"
	if len(jobIDs) == 0 {
		return nil
	}
	_, err := execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $2, locked_at = NULL, attempts = GREATEST(attempts - 1, 0) WHERE id = ANY($1) AND status = $3",
		jobIDs, models.JobStatusQueued, models.JobStatusRunning)
	return err
}

func (q *jobRepository) FinishJob(ctx context.Context, tx pgx.Tx, jobID uuid.UUID, result json.RawMessage, finishedAt time.Time) error {
	ctxt := "JobRepository-FinishJob"
	_, err := execute(ctx, tx, ctxt, "UPDATE jobs SET status = $2, locked_at = NULL, result = $3::jsonb, error = NULL, finished_at = $4 WHERE id = $1",
		jobID, models.JobStatusCompleted, result, finishedAt)
	return err
}

func (q *jobRepository) RetryJob(ctx context.Context, jobID uuid.UUID, runAt time.Time, failure string) error {
	ctxt := "JobRepository-RetryJob"
	_, err := execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $2, locked_at = NULL, run_at = $3, error = $4 WHERE id = $1",
		jobID, models.JobStatusQueued, runAt, failure)
	return err
}

func (q *jobRepository) FailJob(ctx context.Context, jobID uuid.UUID, failedAt time.Time, failure string) error {
	ctxt := "JobRepository-FailJob"
	_, err := execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $2, locked_at = NULL, error = $3, finished_at = $4 WHERE id = $1 AND status <> $5",
		jobID, models.JobStatusFailed, failure, failedAt, models.JobStatusCompleted)
	return err
}

func (q *jobRepository) UnlockStuckJobs(ctx context.Context, lockedBefore, now time.Time, maxAttempts int) (int64, error) {
	ctxt := "JobRepository-UnlockStuckJobs"
	return execute(ctx, q.dbWrite, ctxt, `UPDATE jobs SET
		status = CASE WHEN attempts >= $3 THEN $4 ELSE $5 END
		, finished_at = CASE WHEN attempts >= $3 THEN $2::timestamptz END
		, locked_at = NULL
		, run_at = $2
		, error = 'the server stopped during the job'
	WHERE status = $6
		AND locked_at < $1`, lockedBefore, now, maxAttempts, models.JobStatusFailed, models.JobStatusQueued, models.JobStatusRunning)
}
