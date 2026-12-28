package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/roysitumorang/lestari-backend/externals"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// Kafka holds the clients of the job queue. They are there once Connect succeeded; the server runs without it.
type Kafka struct {
	Client       *externals.KafkaClient
	RetryClients []*externals.KafkaClient // one per attempt after the first
	ShareWorkers int                      // jobs handled at once in a share group (KAFKA_SHARE_WORKERS)
	brokers      []string
	share        bool
}

// NewKafka prepares the job queue without connecting to KAFKA_BROKERS; nil with JOB_QUEUE_DRIVER=postgres
func NewKafka(cfg Config) (*Kafka, error) {
	if cfg.JobQueueDriver == models.JobQueueDriverPostgres {
		return nil, nil
	}
	response := &Kafka{brokers: cfg.KafkaBrokers, share: cfg.KafkaConsumer == models.KafkaConsumerShare}
	if response.share {
		var err error
		if response.ShareWorkers, err = models.ParseKafkaShareWorkers(cfg.KafkaShareWorkers); err != nil {
			return nil, err
		}
	}
	return response, nil
}

// Connect connects to the brokers and creates the topics. After an error it can be called again.
func (q *Kafka) Connect(ctx context.Context) (err error) {
	ctxt := "Config-Kafka-Connect"
	defer func() {
		if err != nil {
			q.Disconnect()
		}
	}()
	if q.share {
		q.Client, err = externals.NewKafkaShareClient(ctx, q.brokers)
	} else {
		q.Client, err = externals.NewKafkaClient(ctx, q.brokers)
	}
	if err != nil {
		helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrNewKafkaClient")
		return
	}
	if err = q.Client.Ping(ctx); err != nil {
		err = fmt.Errorf("kafka: no answer from KAFKA_BROKERS %v: %w", q.brokers, err)
		return
	}
	// an empty payload creates the topic
	for _, topic := range models.SliceTopics {
		if err = q.Client.PublishTo(ctx, topic, models.TopicPayload{}); err != nil {
			helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrPublishTo")
			return
		}
	}
	// a failed job waits on a retry topic per attempt
	for attempts := 1; attempts < models.JobMaxAttempts; attempts++ {
		if err = q.Client.PublishTo(ctx, models.KafkaRetryTopic(attempts), models.TopicPayload{}); err != nil {
			helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrPublishTo")
			return
		}
		kafkaRetryClient, errRetry := externals.NewKafkaRetryClient(ctx, q.brokers, attempts)
		if err = errRetry; err != nil {
			helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrNewKafkaRetryClient")
			return
		}
		q.RetryClients = append(q.RetryClients, kafkaRetryClient)
	}
	return
}

// Disconnect closes the clients; Connect makes new ones.
func (q *Kafka) Disconnect() {
	q.Close()
	q.Client, q.RetryClients = nil, nil
}

// Publish sends the jobs to the topics they name. It answers an error when the brokers did not store all of them.
func (q *Kafka) Publish(ctx context.Context, request ...models.TopicPayload) error {
	if q.Client == nil {
		return errors.New("kafka: not connected")
	}
	return q.Client.Publish(ctx, request...)
}

// Close makes the clients leave their groups together, waiting at most models.KafkaCloseTimeout. A leave during a
// rebalance (another server joining) waits for it; past the timeout the process goes on stopping, and the brokers drop
// its members when their sessions end.
func (q *Kafka) Close() {
	if q == nil {
		return
	}
	externals.CloseKafkaClients(append([]*externals.KafkaClient{q.Client}, q.RetryClients...)...)
}

// validateKafka refuses a job queue that cannot work.
func (c Config) validateKafka() error {
	switch c.JobQueueDriver {
	case models.JobQueueDriverPostgres:
		return nil
	case models.JobQueueDriverKafka:
	default:
		return fmt.Errorf("JOB_QUEUE_DRIVER: %q isn't %s or %s", c.JobQueueDriver, models.JobQueueDriverKafka, models.JobQueueDriverPostgres)
	}
	if len(c.KafkaBrokers) == 0 {
		return errors.New("KAFKA_BROKERS is empty: set it (localhost:9092), or JOB_QUEUE_DRIVER=postgres to do without Kafka")
	}
	if c.KafkaConsumer != models.KafkaConsumerGroup && c.KafkaConsumer != models.KafkaConsumerShare {
		return fmt.Errorf("KAFKA_CONSUMER: %q isn't %s or %s", c.KafkaConsumer, models.KafkaConsumerGroup, models.KafkaConsumerShare)
	}
	_, err := models.ParseKafkaShareWorkers(c.KafkaShareWorkers)
	return err
}
