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
	// The next five are for the worker that claimed the job: attempts, counted by its claim, tells whether it still holds
	// it. When another worker took the job over they change nothing and return ErrJobLost.

	// RenewLock keeps a running job locked.
	RenewLock(ctx context.Context, job *models.Job, now time.Time) error
	// ReleaseJob unlocks a claimed job that did not run (the worker is stopping), giving back its attempt.
	ReleaseJob(ctx context.Context, job *models.Job) error
	// FinishJob stores the result of a completed job.
	FinishJob(ctx context.Context, tx pgx.Tx, job *models.Job, result json.RawMessage, finishedAt time.Time) error
	// RetryJob unlocks the job to run again at runAt; it has to be published again.
	RetryJob(ctx context.Context, job *models.Job, runAt time.Time, failure string) error
	// FailJob keeps the job as failed: it does not run again.
	FailJob(ctx context.Context, job *models.Job, failedAt time.Time, failure string) error

	// FindUnpublishedJobs locks up to limit due jobs that the brokers don't have, earliest first: never published, or
	// published and still queued although that and their due time were before lostBefore. Jobs that another server
	// is publishing are skipped.
	FindUnpublishedJobs(ctx context.Context, tx pgx.Tx, limit int, now, lostBefore time.Time) ([]*models.Job, error)
	// MarkJobsPublished records that the brokers stored the jobs.
	MarkJobsPublished(ctx context.Context, tx pgx.Tx, publishedAt time.Time, jobIDs ...uuid.UUID) error
	// MarkRetryPublished records that the brokers stored the retry after attempts failed ones, if it still waits.
	MarkRetryPublished(ctx context.Context, jobID uuid.UUID, attempts int, publishedAt time.Time) error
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

// held turns the outcome of an update by the worker that claimed the job into ErrJobLost when it matched nothing.
func held(updated int64, err error) error {
	if err == nil && updated == 0 {
		return models.ErrJobLost
	}
	return err
}

func (q *jobRepository) RenewLock(ctx context.Context, job *models.Job, now time.Time) error {
	ctxt := "JobRepository-RenewLock"
	return held(execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET locked_at = $4 WHERE id = $1 AND status = $2 AND attempts = $3",
		job.ID, models.JobStatusRunning, job.Attempts, now))
}

func (q *jobRepository) ReleaseJob(ctx context.Context, job *models.Job) error {
	ctxt := "JobRepository-ReleaseJob"
	return held(execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $4, locked_at = NULL, attempts = GREATEST(attempts - 1, 0) WHERE id = $1 AND status = $2 AND attempts = $3",
		job.ID, models.JobStatusRunning, job.Attempts, models.JobStatusQueued))
}

func (q *jobRepository) FinishJob(ctx context.Context, tx pgx.Tx, job *models.Job, result json.RawMessage, finishedAt time.Time) error {
	ctxt := "JobRepository-FinishJob"
	return held(execute(ctx, tx, ctxt, "UPDATE jobs SET status = $4, locked_at = NULL, result = $5::jsonb, error = NULL, finished_at = $6 WHERE id = $1 AND status = $2 AND attempts = $3",
		job.ID, models.JobStatusRunning, job.Attempts, models.JobStatusCompleted, result, finishedAt))
}

func (q *jobRepository) RetryJob(ctx context.Context, job *models.Job, runAt time.Time, failure string) error {
	ctxt := "JobRepository-RetryJob"
	return held(execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $4, locked_at = NULL, run_at = $5, published_at = NULL, error = $6 WHERE id = $1 AND status = $2 AND attempts = $3",
		job.ID, models.JobStatusRunning, job.Attempts, models.JobStatusQueued, runAt, failure))
}

func (q *jobRepository) FailJob(ctx context.Context, job *models.Job, failedAt time.Time, failure string) error {
	ctxt := "JobRepository-FailJob"
	return held(execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET status = $4, locked_at = NULL, error = $5, finished_at = $6 WHERE id = $1 AND status = $2 AND attempts = $3",
		job.ID, models.JobStatusRunning, job.Attempts, models.JobStatusFailed, failure, failedAt))
}

func (q *jobRepository) FindUnpublishedJobs(ctx context.Context, tx pgx.Tx, limit int, now, lostBefore time.Time) ([]*models.Job, error) {
	ctxt := "JobRepository-FindUnpublishedJobs"
	return queryRows[models.Job](ctx, tx, ctxt, "SELECT "+jobColumns+`
	FROM jobs t
	WHERE t.status = $1
		AND t.run_at <= $2
		AND (t.published_at IS NULL OR t.published_at < $3 AND t.run_at < $3)
	ORDER BY t.run_at, t.id
	LIMIT $4
	FOR UPDATE SKIP LOCKED`, models.JobStatusQueued, now, lostBefore, limit)
}

func (q *jobRepository) MarkJobsPublished(ctx context.Context, tx pgx.Tx, publishedAt time.Time, jobIDs ...uuid.UUID) error {
	ctxt := "JobRepository-MarkJobsPublished"
	_, err := execute(ctx, tx, ctxt, "UPDATE jobs SET published_at = $2 WHERE id = ANY($1)", jobIDs, publishedAt)
	return err
}

func (q *jobRepository) MarkRetryPublished(ctx context.Context, jobID uuid.UUID, attempts int, publishedAt time.Time) error {
	ctxt := "JobRepository-MarkRetryPublished"
	_, err := execute(ctx, q.dbWrite, ctxt, "UPDATE jobs SET published_at = $4 WHERE id = $1 AND status = $2 AND attempts = $3",
		jobID, models.JobStatusQueued, attempts, publishedAt)
	return err
}

func (q *jobRepository) UnlockStuckJobs(ctx context.Context, lockedBefore, now time.Time, maxAttempts int) (int64, error) {
	ctxt := "JobRepository-UnlockStuckJobs"
	return execute(ctx, q.dbWrite, ctxt, `UPDATE jobs SET
		status = CASE WHEN attempts >= $3 THEN $4 ELSE $5 END
		, finished_at = CASE WHEN attempts >= $3 THEN $2::timestamptz END
		, locked_at = NULL
		, run_at = $2
		, published_at = NULL
		, error = 'the server stopped during the job'
	WHERE status = $6
		AND locked_at < $1`, lockedBefore, now, maxAttempts, models.JobStatusFailed, models.JobStatusQueued, models.JobStatusRunning)
}
