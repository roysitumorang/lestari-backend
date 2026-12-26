package router

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"github.com/roysitumorang/lestari-backend/externals"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// Consume handles the queued jobs until stop is done: a job already started finishes (on work, which a stop doesn't
// cancel), no new one starts. Trouble with Kafka is reported and tried again; it never stops the server.
func (q *Service) Consume(stop, work context.Context) error {
	if q.Kafka == nil {
		return q.JobService.Consume(stop, work)
	}
	var g errgroup.Group
	g.Go(func() error {
		q.consumeKafka(stop, work)
		return nil
	})
	for i, kafkaRetryClient := range q.Kafka.RetryClients {
		g.Go(func() error {
			q.consumeKafkaRetries(stop, work, kafkaRetryClient, i+1)
			return nil
		})
	}
	return g.Wait()
}

// kafkaPause is the wait after an error of the brokers.
const kafkaPause = time.Second

// pollKafka returns the next records; false once stop is done. What a stopped poll brought isn't committed, so it is
// consumed again on the next start.
func pollKafka(stop, work context.Context, kafkaClient *externals.KafkaClient, ctxt string) ([]*kgo.Record, bool) {
	fetches := kafkaClient.PollFetches(stop)
	if fetches.IsClientClosed() || stop.Err() != nil {
		return nil, false
	}
	if errs := fetches.Errors(); len(errs) > 0 {
		// the client connects and joins its group again by itself
		helper.Capture(work, slog.LevelError, errs[0].Err, ctxt, "ErrPollFetches")
		select {
		case <-stop.Done():
			return nil, false
		case <-time.After(kafkaPause):
		}
	}
	return fetches.Records(), true
}

// consumeKafka handles the records of the topics, then commits them (in a share group: acknowledges them): records
// polled but not committed when the process stops are consumed again. A failed job goes to the first retry topic.
// Once stop is done it polls no more; the batch being handled finishes and is committed.
func (q *Service) consumeKafka(stop, work context.Context) {
	ctxt := "Router-ConsumeKafka"
	ctx := work
	kafkaClient := q.Kafka.Client
	for {
		records, ok := pollKafka(stop, work, kafkaClient, ctxt)
		if !ok {
			return
		}
		if kafkaClient.Share() {
			// ShareWorkers jobs at a time, each acknowledged as it ends; the batch ends with the last one
			var g errgroup.Group
			g.SetLimit(max(1, q.Kafka.ShareWorkers))
			for _, record := range records {
				g.Go(func() error {
					kafkaClient.Ack(record, q.consumeKafkaRecord(ctx, record))
					return nil
				})
			}
			_ = g.Wait()
			// a failed flush isn't fatal: an unacknowledged job is handed out again once its lock ends
			_ = kafkaClient.FlushAcks(ctx)
			continue
		}
		for _, record := range records {
			q.consumeKafkaRecord(ctx, record)
		}
		// a failed commit isn't fatal: the jobs are handed out again, and the ones that are done do nothing
		_ = kafkaClient.CommitUncommittedOffsets(ctx)
		kafkaClient.AllowRebalance()
	}
}

// consumeKafkaRecord handles a job of the topics; a failed one goes to a retry topic. It answers the share group
// acknowledgement: kgo.AckAccept once handled or waiting on the retry topic, kgo.AckReject when unreadable.
func (q *Service) consumeKafkaRecord(ctx context.Context, record *kgo.Record) kgo.AckStatus {
	ctxt := "Router-ConsumeKafka"
	var message models.TopicPayload
	if err := json.Unmarshal(record.Value, &message); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrUnmarshal")
		return kgo.AckReject
	}
	q.runKafkaJob(ctx, message)
	return kgo.AckAccept
}

// consumeKafkaRetries handles the jobs of models.KafkaRetryTopic(attempts), each models.JobRetryDelay(attempts) after
// it failed; all of a topic's records wait the same delay, so they come due in order
func (q *Service) consumeKafkaRetries(stop, work context.Context, kafkaRetryClient *externals.KafkaClient, attempts int) {
	ctxt := "Router-ConsumeKafkaRetries"
	ctx := work
	delay := models.JobRetryDelay(attempts)
	for {
		records, ok := pollKafka(stop, work, kafkaRetryClient, ctxt)
		if !ok {
			return
		}
		for _, record := range records {
			var message models.TopicPayload
			if err := json.Unmarshal(record.Value, &message); err != nil {
				helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrUnmarshal")
				continue
			}
			if message.ID == uuid.Nil() {
				continue
			}
			if wait := time.Until(record.Timestamp.Add(delay)); wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-stop.Done():
					timer.Stop()
					// not committed: consumed again on the next start
					return
				case <-timer.C:
				}
			}
			q.runKafkaJob(ctx, message)
		}
		_ = kafkaRetryClient.CommitUncommittedOffsets(ctx)
		kafkaRetryClient.AllowRebalance()
	}
}

// runKafkaJob runs a job; a failed one goes to the retry topic of its attempt, or to the dead-letter topic after
// models.JobMaxAttempts.
func (q *Service) runKafkaJob(ctx context.Context, message models.TopicPayload) {
	ctxt := "Router-RunKafkaJob"
	// the empty payload creating the topic
	if message.ID == uuid.Nil() {
		return
	}
	attempts, err := q.JobService.RunJob(ctx, message.ID)
	if err == nil {
		return
	}
	if attempts == 0 {
		// it did not run: its server may have stopped a moment ago (ErrJobRunning), or the database is away. That is no
		// failed attempt, so it is looked at again soon, however often it takes.
		message.Error = err.Error()
		q.republish(ctx, models.KafkaRetryTopic(1), message)
		return
	}
	message.Attempts = attempts
	message.Error = err.Error()
	if attempts < models.JobMaxAttempts {
		q.republish(ctx, models.KafkaRetryTopic(attempts), message)
		return
	}
	if err := q.Kafka.Client.PublishTo(ctx, models.KafkaDeadTopic, message); err != nil {
		// its row is marked as failed, so nothing is lost
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrPublishTo")
	}
}

// republish sends a job to a retry topic. Without the brokers it keeps trying for a while; then the job is given up,
// because nothing would ever run it.
func (q *Service) republish(ctx context.Context, topic string, message models.TopicPayload) {
	ctxt := "Router-Republish"
	var err error
	for range 6 {
		if err = q.Kafka.Client.PublishTo(ctx, topic, message); err == nil {
			return
		}
		time.Sleep(kafkaPause)
	}
	err = errors.Join(errors.New("the job could not be queued again"), err)
	helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrPublishTo")
	q.JobService.FailJob(ctx, message.ID, err)
}
