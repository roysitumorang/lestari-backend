package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

// Publisher queues jobs for the consumer: the Kafka client.
type Publisher interface {
	Publish(ctx context.Context, request ...models.TopicPayload) error
}

// JobHandler does the work of one kind of job in a transaction that is committed together with the completion of the
// job. A job whose server stops halfway runs again, so what leaves the database (an email) may happen twice. The
// result is stored on the job.
type JobHandler func(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error)

// JobService runs background jobs. A job is a row of the table jobs; the queue is Kafka, or that table itself.
type JobService interface {
	// Handle sets what runs the jobs of a kind. Call it while the services are built.
	Handle(kind string, handler JobHandler)
	// StartJob records a job and queues it.
	StartJob(ctx context.Context, request *models.Job) (*models.JobResponse, error)
	// RunJob runs a queued job. When that fails it returns how many attempts failed so far; the job is then due again
	// after JobRetryDelay, or failed after JobMaxAttempts. A job that is already done does nothing.
	RunJob(ctx context.Context, jobID uuid.UUID) (attempts int, err error)
	// FailJob gives a job up.
	FailJob(ctx context.Context, jobID uuid.UUID, failure error)
	// Consume runs the due jobs of the table until stop is done, for the driver postgres. Jobs run on work, which a stop
	// doesn't cancel: the job running finishes, the claimed ones not started yet are handed back.
	Consume(stop, work context.Context) error
}

type jobService struct {
	jobRepository repositories.JobRepository
	publisher     Publisher
	handlers      map[string]JobHandler
	// a job started in this process wakes its worker before the next poll
	wake chan struct{}
}

// NewJobService queues the jobs with publisher; without one they wait in the table for Consume.
func NewJobService(
	jobRepository repositories.JobRepository,
	publisher Publisher,
) JobService {
	return &jobService{
		jobRepository: jobRepository,
		publisher:     publisher,
		handlers:      map[string]JobHandler{},
		wake:          make(chan struct{}, 1),
	}
}

func (q *jobService) Handle(kind string, handler JobHandler) {
	q.handlers[kind] = handler
}

func (q *jobService) StartJob(ctx context.Context, request *models.Job) (*models.JobResponse, error) {
	ctxt := "JobService-StartJob"
	if request.Payload == nil {
		request.Payload = json.RawMessage("{}")
	}
	var err error
	if request.ID, err = q.jobRepository.CreateJob(ctx, request); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateJob")
		return nil, err
	}
	if q.publisher == nil {
		select {
		case q.wake <- struct{}{}:
		default:
		}
	} else if err = q.publisher.Publish(ctx, request.TopicPayload()); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrPublish")
		q.FailJob(ctx, request.ID, err)
		return nil, helper.NewError(503, "queue_unavailable", "The task could not be started. Please try again in a minute.")
	}
	return &models.JobResponse{JobID: request.ID, Status: models.JobStatusQueued}, nil
}

func (q *jobService) FailJob(ctx context.Context, jobID uuid.UUID, failure error) {
	ctxt := "JobService-FailJob"
	if err := q.jobRepository.FailJob(ctx, jobID, time.Now(), failure.Error()); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFailJob")
	}
}

func (q *jobService) RunJob(ctx context.Context, jobID uuid.UUID) (int, error) {
	ctxt := "JobService-RunJob"
	now := time.Now()
	job, err := q.jobRepository.ClaimJob(ctx, jobID, now, now.Add(-models.JobLockTimeout))
	if err != nil {
		if !errors.Is(err, models.ErrJobRunning) {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrClaimJob")
		}
		return 0, err
	}
	if job == nil {
		return 0, nil
	}
	return job.Attempts, q.run(ctx, job)
}

// run does a claimed job and records its outcome.
func (q *jobService) run(ctx context.Context, job *models.Job) error {
	ctxt := "JobService-run"
	start := time.Now()
	err := q.do(ctx, job)
	now := time.Now()
	switch {
	case err == nil:
		helper.Log(ctx, slog.LevelInfo, helper.Sprintf("job %s (%s) done in %s", job.ID, job.Kind, now.Sub(start)), ctxt, "")
	case job.Attempts >= models.JobMaxAttempts:
		helper.Capture(ctx, slog.LevelError, fmt.Errorf("job %s failed for good after %d attempts: %w", job.Kind, job.Attempts, err), ctxt, "ErrDo")
		q.FailJob(ctx, job.ID, err)
	default:
		helper.Log(ctx, slog.LevelError, helper.Sprintf("job %s (%s) attempt %d failed: %s", job.ID, job.Kind, job.Attempts, err), ctxt, "ErrDo")
		if err := q.jobRepository.RetryJob(ctx, job.ID, now.Add(models.JobRetryDelay(job.Attempts)), err.Error()); err != nil {
			// the lock gets too old: it runs again then
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrRetryJob")
		}
	}
	return err
}

// do runs the handler of a job and completes the job in the same transaction. A panic counts as a failure.
func (q *jobService) do(parent context.Context, job *models.Job) (err error) {
	ctx, cancel := context.WithTimeout(parent, models.JobTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			helper.CapturePanic(ctx, r, "job "+job.Kind)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	handler, ok := q.handlers[job.Kind]
	if !ok {
		return fmt.Errorf("no handler for jobs of kind %q", job.Kind)
	}
	go q.renewLock(ctx, job.ID)
	tx, err := repositories.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	response, err := handler(ctx, tx, job)
	if err != nil {
		return err
	}
	result, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if err = q.jobRepository.FinishJob(ctx, tx, job.ID, result, time.Now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// renewLock keeps a job locked while it runs, so no other worker takes it for a job whose server stopped.
func (q *jobService) renewLock(ctx context.Context, jobID uuid.UUID) {
	ctxt := "JobService-renewLock"
	ticker := time.NewTicker(models.JobHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := q.jobRepository.RenewLock(ctx, jobID, time.Now()); err != nil && ctx.Err() == nil {
				helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrRenewLock")
			}
		}
	}
}

func (q *jobService) Consume(stop, work context.Context) error {
	ctxt := "JobService-Consume"
	ctx := work
	ticker := time.NewTicker(models.JobPollInterval)
	defer ticker.Stop()
	var recoveredAt time.Time
	for {
		if now := time.Now(); now.Sub(recoveredAt) >= time.Minute {
			recoveredAt = now
			if n, err := q.jobRepository.UnlockStuckJobs(ctx, now.Add(-models.JobLockTimeout), now, models.JobMaxAttempts); err != nil {
				helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUnlockStuckJobs")
			} else if n > 0 {
				helper.Log(ctx, slog.LevelInfo, helper.Sprintf("%d stuck jobs due again", n), ctxt, "")
			}
		}
		// a full batch means more may be due: claim again at once
		for stop.Err() == nil {
			jobs, err := q.jobRepository.ClaimJobs(ctx, models.JobBatchSize, time.Now())
			if err != nil {
				helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrClaimJobs")
				break
			}
			for i, job := range jobs {
				if stop.Err() != nil {
					// stopping: the jobs not started go back, due at once for the next worker
					q.release(ctx, jobs[i:])
					return nil
				}
				_ = q.run(ctx, job)
			}
			if len(jobs) < models.JobBatchSize {
				break
			}
		}
		select {
		case <-stop.Done():
			return nil
		case <-ticker.C:
		case <-q.wake:
		}
	}
}

// release hands back claimed jobs that didn't start: unlocked, their attempt not counted
func (q *jobService) release(ctx context.Context, jobs []*models.Job) {
	ctxt := "JobService-release"
	jobIDs := make([]uuid.UUID, 0, len(jobs))
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
	}
	if err := q.jobRepository.ReleaseJobs(ctx, jobIDs...); err != nil {
		// the lock gets too old: they run then
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrReleaseJobs")
	}
}
