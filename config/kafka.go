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

// Kafka holds the clients of the job queue
type Kafka struct {
	Client       *externals.KafkaClient
	RetryClients []*externals.KafkaClient // one per attempt after the first
	ShareWorkers int                      // jobs handled at once in a share group (KAFKA_SHARE_WORKERS)
}

// NewKafka connects to KAFKA_BROKERS and creates the topics; nil with JOB_QUEUE_DRIVER=postgres
func NewKafka(ctx context.Context, cfg Config) (response *Kafka, err error) {
	ctxt := "Config-NewKafka"
	if cfg.JobQueueDriver == models.JobQueueDriverPostgres {
		return nil, nil
	}
	response = &Kafka{}
	defer func() {
		if err != nil {
			response.Close()
			response = nil
		}
	}()
	if cfg.KafkaConsumer == models.KafkaConsumerShare {
		if response.ShareWorkers, err = models.ParseKafkaShareWorkers(cfg.KafkaShareWorkers); err == nil {
			response.Client, err = externals.NewKafkaShareClient(ctx, cfg.KafkaBrokers)
		}
	} else {
		response.Client, err = externals.NewKafkaClient(ctx, cfg.KafkaBrokers)
	}
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrNewKafkaClient")
		return
	}
	if err = response.Client.Ping(ctx); err != nil {
		err = fmt.Errorf("kafka: no answer from KAFKA_BROKERS %v (start it, or set JOB_QUEUE_DRIVER=postgres): %w", cfg.KafkaBrokers, err)
		return
	}
	// an empty payload creates the topic
	for _, topic := range models.SliceTopics {
		if err = response.Client.PublishTo(ctx, topic, models.TopicPayload{}); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrPublishTo")
			return
		}
	}
	// a failed job waits on a retry topic per attempt
	for attempts := 1; attempts < models.JobMaxAttempts; attempts++ {
		if err = response.Client.PublishTo(ctx, models.KafkaRetryTopic(attempts), models.TopicPayload{}); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrPublishTo")
			return
		}
		kafkaRetryClient, errRetry := externals.NewKafkaRetryClient(ctx, cfg.KafkaBrokers, attempts)
		if err = errRetry; err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrNewKafkaRetryClient")
			return
		}
		response.RetryClients = append(response.RetryClients, kafkaRetryClient)
	}
	return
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
