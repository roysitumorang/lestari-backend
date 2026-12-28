package models

import (
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"github.com/goccy/go-json"
)

// The job queue behind the background jobs: env JOB_QUEUE_DRIVER picks Kafka (the default) or the table jobs in
// PostgreSQL. Either way the row in jobs keeps what a job is, its status and its result; Kafka carries only its id.
const (
	JobQueueDriverKafka    = "kafka"
	JobQueueDriverPostgres = "postgres"
)

// How the Kafka driver consumes the job topic: env KAFKA_CONSUMER picks a consumer group (the default), where each
// partition goes to one server, or a share group (KIP-932, Kafka 4.2+), where every server takes jobs from every
// partition, each job locked to one server until it acknowledges it. The retry topics always use consumer groups:
// their jobs wait their delay in order.
const (
	KafkaConsumerGroup = "group"
	KafkaConsumerShare = "share"
	// KafkaShareGroupSuffix makes the name of the share group from the consumer group's: both kinds share one namespace
	KafkaShareGroupSuffix = "-share"
	// KafkaShareMaxRecords is how many jobs a server holds at once in a share group; each stays locked to it for the
	// broker's share.record.lock.duration.ms (30 seconds by default)
	KafkaShareMaxRecords = 20
	// DefaultKafkaShareWorkers is how many jobs a server handles at once in a share group (env KAFKA_SHARE_WORKERS,
	// 1 to KafkaShareMaxRecords)
	DefaultKafkaShareWorkers = 4
	// KafkaCloseTimeout is how long a stop waits for the Kafka clients to leave their groups
	KafkaCloseTimeout = 5 * time.Second
	// KafkaPublishTimeout is how long a publish waits for the brokers to store its jobs
	KafkaPublishTimeout = 10 * time.Second
	// KafkaRetryInterval is the wait before the brokers are tried again when they don't answer
	KafkaRetryInterval = 5 * time.Second
	// KafkaShareFeature is the broker feature of share groups, at least version 1 when they are on
	KafkaShareFeature = "share.version"
)

const (
	// JobBatchSize is how many due jobs a worker claims at once
	JobBatchSize = 10
	// JobPollInterval is how often a worker looks for due jobs; a job started by the same process wakes it at once
	JobPollInterval = time.Second
	// JobMaxAttempts is how many times a job runs before it is kept as failed
	JobMaxAttempts = 5
	// JobTimeout is how long one run of a job may take
	JobTimeout = 30 * time.Minute
	// JobHeartbeat is how often a running job renews its lock
	JobHeartbeat = 30 * time.Second
	// JobLockTimeout is how old the lock of a running job may get: past it, its worker stopped and the job is due again
	JobLockTimeout = 2 * time.Minute
	// JobRepublishAfter is how long a published job may stay queued after it was due: past it, the brokers have probably
	// lost it, so it is published again. A second record does no harm, the job runs once.
	JobRepublishAfter = 10 * time.Minute
)

const (
	JobStatusQueued    = "queued"
	JobStatusRunning   = "running"
	JobStatusCompleted = "completed"
	JobStatusFailed    = "failed"

	JobKindStockRecalculate  = "stock_recalculate"
	JobKindRebuildDailySales = "rebuild_daily_sales"
	JobKindSendInvitation    = "send_invitation"
)

var (
	// ErrKafkaShareGroupsOff is returned when the brokers don't have share groups on (Kafka before 4.2, or
	// share.version 0)
	ErrKafkaShareGroupsOff = errors.New("kafka: share groups are off on the brokers (share.version < 1); turn them on with kafka-features.sh --bootstrap-server <broker> upgrade --feature share.version=1, or use KAFKA_CONSUMER=group")
	// ErrKafkaTopicsGone is returned when the brokers no longer know the topics: they came back without their data. The
	// clients then have to be made again.
	ErrKafkaTopicsGone = errors.New("kafka: the brokers lost the topics")
	// ErrJobRunning is returned for a job that a worker is running, or was running when it stopped a moment ago.
	ErrJobRunning = errors.New("the job is already running")
	// ErrJobLost is returned to a worker that no longer holds its job: it stopped renewing the lock for JobLockTimeout, so
	// the job was given to another one. What it did is rolled back.
	ErrJobLost = errors.New("the job was taken over by another worker")
)

// ParseKafkaShareWorkers reads env KAFKA_SHARE_WORKERS: empty is DefaultKafkaShareWorkers
func ParseKafkaShareWorkers(value string) (int, error) {
	if value == "" {
		return DefaultKafkaShareWorkers, nil
	}
	workers, err := strconv.Atoi(value)
	if err != nil || workers < 1 || workers > KafkaShareMaxRecords {
		return 0, fmt.Errorf("KAFKA_SHARE_WORKERS: %q isn't a number from 1 to %d", value, KafkaShareMaxRecords)
	}
	return workers, nil
}

type Topic string

func (q Topic) String() string {
	return string(q)
}

// TopicJob carries the jobs. The names start with "lestari-", so another service can use the same brokers.
const TopicJob Topic = "lestari-job"

// SliceTopics lists the topics consumed at once; the retry topics have consumers of their own.
var SliceTopics = []string{
	TopicJob.String(),
}

// TopicPayload is a record of the topics: which job to run.
type TopicPayload struct {
	Topic Topic     `json:"topic"`
	Event string    `json:"event"` // the kind of the job
	ID    uuid.UUID `json:"id"`
	// the failed attempts so far and the last error, on a retry or dead-letter topic
	Attempts int    `json:"attempts,omitempty"`
	Error    string `json:"error,omitempty"`
}

// KafkaDeadTopic gets the jobs that failed JobMaxAttempts times, kept for the broker's retention (log.retention.hours,
// 7 days by default) and consumed by nobody. A job that failed for the n-th time before that goes to
// KafkaRetryTopic(n), consumed JobRetryDelay(n) after.
const KafkaDeadTopic = "lestari-job-dead"

// KafkaRetryTopic is the topic of the jobs whose attempts-th run failed, 1 to JobMaxAttempts-1
func KafkaRetryTopic(attempts int) string {
	return "lestari-job-retry-" + strconv.Itoa(attempts)
}

// JobRetryDelay is the wait before a job's next run after its attempts-th one failed: 10s, 40s, 1m30s, 2m40s...
func JobRetryDelay(attempts int) time.Duration {
	attempts = max(attempts, 1)
	return time.Duration(attempts*attempts) * 10 * time.Second
}

// Job is a background task.
type Job struct {
	ID      uuid.UUID
	StoreID uuid.UUID
	// CreatedBy is who started the job; its changes are made in their name
	CreatedBy uuid.UUID
	Kind      string
	Payload   json.RawMessage
	Attempts  int
	CreatedAt time.Time
}

// TopicPayload is what the queue carries of the job.
func (q *Job) TopicPayload() TopicPayload {
	return TopicPayload{Topic: TopicJob, Event: q.Kind, ID: q.ID}
}

// JobResponse is the data of the endpoints that start a background job.
type JobResponse struct {
	JobID  uuid.UUID `json:"job_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Status string    `json:"status" example:"queued"`
}
