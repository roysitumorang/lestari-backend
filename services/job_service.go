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

// Publisher queues jobs for the consumers: Kafka.
type Publisher interface {
	Publish(ctx context.Context, request ...models.TopicPayload) error
}

// JobHandler does the work of one kind of job in a transaction that is committed together with the completion of the
// job. A job whose server stops halfway runs again, so what leaves the database (an email) may happen twice; ctx ends
// when another worker took the job over. The result is stored on the job.
type JobHandler func(ctx context.Context, tx pgx.Tx, job *models.Job) (any, error)

// JobService runs background jobs. A job is a row of the table jobs; the queue is Kafka, or that table itself. With
// Kafka the table is its outbox: a job stays there, unpublished, until the brokers confirm that they stored it.
type JobService interface {
	// Handle sets what runs the jobs of a kind. Call it while the services are built.
	Handle(kind string, handler JobHandler)
	// StartJob records a job, for Relay to publish or Consume to run. It doesn't wait for Kafka, nor need it.
	StartJob(ctx context.Context, request *models.Job) (*models.JobResponse, error)
	// RunJob runs a queued job. When that fails it returns how many attempts failed so far; the job is then due again
	// after JobRetryDelay, or failed after JobMaxAttempts. A job that is already done does nothing. ErrJobLost means that
	// another worker has it now.
	RunJob(ctx context.Context, jobID uuid.UUID) (attempts int, err error)
	// RetryPublished records that the brokers have the retry of a job; otherwise Relay publishes it once it is due.
	RetryPublished(ctx context.Context, jobID uuid.UUID, attempts int)
	// Relay publishes the jobs that the brokers don't have, until stop is done: new ones at once, the ones left from a
	// time without brokers when they are back. It returns ErrKafkaTopicsGone when it can't go on with this connection. A
	// job whose confirmation got lost is published twice, and runs once.
	Relay(stop context.Context) error
	// Consume runs the due jobs of the table until stop is done, for the driver postgres. Jobs run on work, which a stop
	// doesn't cancel: the job running finishes, the claimed ones not started yet are handed back.
	Consume(stop, work context.Context) error
}

type jobService struct {
	jobRepository repositories.JobRepository
	publisher     Publisher
	handlers      map[string]JobHandler
	// a job started in this process wakes Relay or Consume before the next poll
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
		helper.LogError(ctx, err, ctxt, "ErrCreateJob")
		return nil, err
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return &models.JobResponse{JobID: request.ID, Status: models.JobStatusQueued}, nil
}

func (q *jobService) RetryPublished(ctx context.Context, jobID uuid.UUID, attempts int) {
	ctxt := "JobService-RetryPublished"
	if err := q.jobRepository.MarkRetryPublished(ctx, jobID, attempts, time.Now()); err != nil {
		// Relay publishes it a second time then
		helper.LogError(ctx, err, ctxt, "ErrMarkRetryPublished")
	}
}

func (q *jobService) Relay(stop context.Context) error {
	ctxt := "JobService-Relay"
	ctx := stop
	ticker := time.NewTicker(models.JobPollInterval)
	defer ticker.Stop()
	var recoveredAt, failingSince time.Time
	for {
		q.unlockStuckJobs(ctx, &recoveredAt)
		published := models.JobBatchSize
		var err error
		// a full batch means more may be waiting
		for published == models.JobBatchSize && err == nil && stop.Err() == nil {
			published, err = q.publishJobs(ctx)
		}
		if stop.Err() != nil {
			// what was being published stays unpublished: the next start does it again
			return nil
		}
		if errors.Is(err, models.ErrKafkaTopicsGone) {
			return err
		}
		if err != nil {
			if failingSince.IsZero() {
				// reported once per outage
				failingSince = time.Now()
				helper.Capture(ctx, slog.LevelError, fmt.Errorf("jobs wait in the database until they can be published: %w", err), ctxt, "ErrPublishJobs")
			}
			select {
			case <-stop.Done():
				return nil
			case <-time.After(models.KafkaRetryInterval):
			}
			continue
		}
		if !failingSince.IsZero() && published > 0 {
			helper.Log(ctx, slog.LevelInfo, helper.Sprintf("publishing jobs again, after %s", time.Since(failingSince).Round(time.Second)), ctxt, "")
			failingSince = time.Time{}
		}
		select {
		case <-stop.Done():
			return nil
		case <-ticker.C:
		case <-q.wake:
		}
	}
}

// publishJobs publishes a batch of jobs and marks them in the transaction that keeps them locked, so two servers don't
// send the same ones. When the server stops or the brokers fail in between, they stay unpublished.
func (q *jobService) publishJobs(ctx context.Context) (int, error) {
	tx, err := repositories.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	now := time.Now()
	jobs, err := q.jobRepository.FindUnpublishedJobs(ctx, tx, models.JobBatchSize, now, now.Add(-models.JobRepublishAfter))
	if err != nil || len(jobs) == 0 {
		return 0, err
	}
	payloads := make([]models.TopicPayload, len(jobs))
	jobIDs := make([]uuid.UUID, len(jobs))
	for i, job := range jobs {
		payloads[i], jobIDs[i] = job.TopicPayload(), job.ID
	}
	if err = q.publisher.Publish(ctx, payloads...); err != nil {
		return 0, err
	}
	if err = q.jobRepository.MarkJobsPublished(ctx, tx, time.Now(), jobIDs...); err != nil {
		return 0, err
	}
	return len(jobs), tx.Commit(ctx)
}

// unlockStuckJobs makes the jobs of stopped servers due again, once a minute.
func (q *jobService) unlockStuckJobs(ctx context.Context, unlockedAt *time.Time) {
	ctxt := "JobService-unlockStuckJobs"
	now := time.Now()
	if now.Sub(*unlockedAt) < time.Minute {
		return
	}
	*unlockedAt = now
	if n, err := q.jobRepository.UnlockStuckJobs(ctx, now.Add(-models.JobLockTimeout), now, models.JobMaxAttempts); err != nil {
		helper.LogError(ctx, err, ctxt, "ErrUnlockStuckJobs")
	} else if n > 0 {
		helper.Log(ctx, slog.LevelInfo, helper.Sprintf("%d stuck jobs due again", n), ctxt, "")
	}
}

func (q *jobService) RunJob(ctx context.Context, jobID uuid.UUID) (int, error) {
	ctxt := "JobService-RunJob"
	now := time.Now()
	job, err := q.jobRepository.ClaimJob(ctx, jobID, now, now.Add(-models.JobLockTimeout))
	if err != nil {
		if !errors.Is(err, models.ErrJobRunning) {
			helper.LogError(ctx, err, ctxt, "ErrClaimJob")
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
	var errRecord error
	switch {
	case err == nil:
		helper.Log(ctx, slog.LevelInfo, helper.Sprintf("job %s (%s) done in %s", job.ID, job.Kind, now.Sub(start)), ctxt, "")
		return nil
	case errors.Is(err, models.ErrJobLost):
		errRecord = err
	case job.Attempts >= models.JobMaxAttempts:
		helper.Capture(ctx, slog.LevelError, fmt.Errorf("job %s failed for good after %d attempts: %w", job.Kind, job.Attempts, err), ctxt, "ErrDo")
		errRecord = q.jobRepository.FailJob(ctx, job, now, err.Error())
	default:
		helper.Log(ctx, slog.LevelError, helper.Sprintf("job %s (%s) attempt %d failed: %s", job.ID, job.Kind, job.Attempts, err), ctxt, "ErrDo")
		errRecord = q.jobRepository.RetryJob(ctx, job, now.Add(models.JobRetryDelay(job.Attempts)), err.Error())
	}
	if errors.Is(errRecord, models.ErrJobLost) {
		helper.Log(ctx, slog.LevelWarn, helper.Sprintf("job %s (%s) attempt %d was taken over by another worker: its changes are rolled back", job.ID, job.Kind, job.Attempts), ctxt, "ErrJobLost")
		return models.ErrJobLost
	}
	if errRecord != nil {
		// the lock gets too old: it runs again then
		helper.LogError(ctx, errRecord, ctxt, "ErrRecord")
	}
	return err
}

// do runs the handler of a job and completes the job in the same transaction. A panic counts as a failure.
func (q *jobService) do(parent context.Context, job *models.Job) (err error) {
	parent = models.WithAuditor(parent, &models.Auditor{UserID: job.CreatedBy, StoreID: job.StoreID})
	ctx, cancel := context.WithTimeout(parent, models.JobTimeout)
	defer cancel()
	ctx, lose := context.WithCancelCause(ctx)
	defer lose(nil)
	defer func() {
		if err != nil && errors.Is(context.Cause(ctx), models.ErrJobLost) {
			err = models.ErrJobLost
		}
	}()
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
	go q.renewLock(ctx, job, lose)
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
	if err = q.jobRepository.FinishJob(ctx, tx, job, result, time.Now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// renewLock keeps a job locked while it runs, so no other worker takes it for a job whose server stopped. When one did
// (this process was frozen), the job is lost: lose stops it.
func (q *jobService) renewLock(ctx context.Context, job *models.Job, lose context.CancelCauseFunc) {
	ctxt := "JobService-renewLock"
	ticker := time.NewTicker(models.JobHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			err := q.jobRepository.RenewLock(ctx, job, time.Now())
			if errors.Is(err, models.ErrJobLost) {
				lose(err)
				return
			}
			if err != nil && ctx.Err() == nil {
				helper.LogError(ctx, err, ctxt, "ErrRenewLock")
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
		q.unlockStuckJobs(ctx, &recoveredAt)
		// a full batch means more may be due: claim again at once
		for stop.Err() == nil {
			jobs, err := q.jobRepository.ClaimJobs(ctx, models.JobBatchSize, time.Now())
			if err != nil {
				helper.LogError(ctx, err, ctxt, "ErrClaimJobs")
				break
			}
			for i, job := range jobs {
				if stop.Err() != nil {
					// stopping: the jobs not started go back, due at once for the next worker
					q.release(ctx, jobs[i:])
					return nil
				}
				// the jobs before it may have taken longer than its lock lasts
				if err := q.jobRepository.RenewLock(ctx, job, time.Now()); err != nil {
					helper.Log(ctx, slog.LevelWarn, helper.Sprintf("job %s (%s) not started: %s", job.ID, job.Kind, err), ctxt, "ErrRenewLock")
					continue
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
	for _, job := range jobs {
		if err := q.jobRepository.ReleaseJob(ctx, job); err != nil && !errors.Is(err, models.ErrJobLost) {
			// the lock gets too old: it runs then
			helper.LogError(ctx, err, ctxt, "ErrReleaseJob")
		}
	}
}
