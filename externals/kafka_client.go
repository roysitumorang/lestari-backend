package externals

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/roysitumorang/lestari-backend/build"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

type KafkaClient struct {
	client *kgo.Client
	// share: a share group member, whose records are acknowledged one by one (Ack, FlushAcks) instead of committed
	share bool
}

func NewKafkaClient(ctx context.Context, brokers []string) (*KafkaClient, error) {
	return newKafkaClient(ctx, brokers, build.AppName, models.SliceTopics...)
}

// NewKafkaRetryClient consumes models.KafkaRetryTopic(attempts), in its own consumer group: its records wait their
// delay, which would hold up the other topics
func NewKafkaRetryClient(ctx context.Context, brokers []string, attempts int) (*KafkaClient, error) {
	topic := models.KafkaRetryTopic(attempts)
	return newKafkaClient(ctx, brokers, build.AppName+"-"+topic, topic)
}

// NewKafkaShareClient consumes the job topics in share group models.KafkaShareGroupSuffix (KAFKA_CONSUMER=share):
// every server takes jobs from every partition. Before joining, the group's share.auto.offset.reset is set: earliest
// on a new install, latest when the consumer group of KAFKA_CONSUMER=group consumed the topics before, as its jobs
// were handled (let the queue empty before switching).
func NewKafkaShareClient(ctx context.Context, brokers []string) (*KafkaClient, error) {
	ctxt := "KafkaClient-NewKafkaShareClient"
	group := build.AppName + models.KafkaShareGroupSuffix
	// a broker just started has no group coordinator for a while: asked again for up to a minute
	deadline := time.Now().Add(time.Minute)
	for {
		err := prepareShareGroup(ctx, brokers, group, build.AppName)
		if err == nil {
			break
		}
		if !kerr.IsRetriable(err) || time.Now().After(deadline) {
			helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrPrepareShareGroup")
			return nil, helper.Unexpected(err)
		}
		helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrPrepareShareGroup")
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ShareGroup(group),
		kgo.AllowAutoTopicCreation(),
		kgo.ConsumeTopics(models.SliceTopics...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		// without brokers a publish ends with an error instead of waiting for them
		kgo.RecordDeliveryTimeout(models.KafkaPublishTimeout),
		// also for a record that may have reached them: it could arrive twice, but a job runs only once (jobs.status)
		kgo.AllowIdempotentProduceCancellation(),
		// only what is handled is held: a buffered record is locked to this server as well
		kgo.ShareMaxRecords(models.KafkaShareMaxRecords),
		kgo.ShareMaxRecordsStrict(),
		kgo.ShareAckCallback(func(_ *kgo.Client, results kgo.ShareAckResults) {
			for _, result := range results {
				if result.Err != nil {
					helper.Log(ctx, slog.LevelWarn, fmt.Sprintf("acknowledge %s[%d]: %v", result.Topic, result.Partition, result.Err), ctxt, "ErrAck")
				}
			}
		}),
	)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrNewClient")
		return nil, helper.Unexpected(err)
	}
	return &KafkaClient{client: client, share: true}, nil
}

// checkShareGroupsOn answers models.ErrKafkaShareGroupsOff unless the brokers' finalized feature share.version is at
// least 1
func checkShareGroupsOn(ctx context.Context, admin *kgo.Client) error {
	response, err := kmsg.NewPtrApiVersionsRequest().RequestWith(ctx, admin)
	if err != nil {
		return err
	}
	if err = kerr.ErrorForCode(response.ErrorCode); err != nil {
		return err
	}
	for _, feature := range response.FinalizedFeatures {
		if feature.Name == models.KafkaShareFeature && feature.MaxVersionLevel >= 1 {
			return nil
		}
	}
	return models.ErrKafkaShareGroupsOff
}

// prepareShareGroup sets the share group's share.auto.offset.reset before any member joins (it applies when a
// member first reads a partition), and waits until the brokers use it
func prepareShareGroup(ctx context.Context, brokers []string, shareGroup, consumerGroup string) error {
	admin, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return err
	}
	defer admin.Close()
	if err = checkShareGroupsOn(ctx, admin); err != nil {
		return err
	}
	reset := "earliest"
	// the consumer group's committed offsets: the jobs up to them were handled
	fetch := kmsg.NewPtrOffsetFetchRequest()
	group := kmsg.NewOffsetFetchRequestGroup()
	group.Group = consumerGroup
	fetch.Groups = append(fetch.Groups, group)
	fetched, err := fetch.RequestWith(ctx, admin)
	if err != nil {
		return err
	}
	for _, g := range fetched.Groups {
		// a group that never existed answers no offsets, not an error
		if err = kerr.ErrorForCode(g.ErrorCode); err != nil && !errors.Is(err, kerr.GroupIDNotFound) {
			return err
		}
		for _, topic := range g.Topics {
			if !slices.Contains(models.SliceTopics, topic.Topic) {
				continue
			}
			for _, partition := range topic.Partitions {
				if partition.Offset >= 0 {
					reset = "latest"
				}
			}
		}
	}
	alter := kmsg.NewPtrIncrementalAlterConfigsRequest()
	resource := kmsg.NewIncrementalAlterConfigsRequestResource()
	resource.ResourceType = kmsg.ConfigResourceTypeGroupConfig
	resource.ResourceName = shareGroup
	setting := kmsg.NewIncrementalAlterConfigsRequestResourceConfig()
	setting.Name = "share.auto.offset.reset"
	setting.Op = kmsg.IncrementalAlterConfigOpSet
	setting.Value = kmsg.StringPtr(reset)
	resource.Configs = append(resource.Configs, setting)
	alter.Resources = append(alter.Resources, resource)
	altered, err := alter.RequestWith(ctx, admin)
	if err != nil {
		return err
	}
	for _, r := range altered.Resources {
		if err = kerr.ErrorForCode(r.ErrorCode); err != nil {
			return fmt.Errorf("share.auto.offset.reset of %s: %w", shareGroup, err)
		}
	}
	// the brokers apply a group config a little after accepting it
	deadline := time.Now().Add(30 * time.Second)
	for {
		describe := kmsg.NewPtrDescribeConfigsRequest()
		described := kmsg.NewDescribeConfigsRequestResource()
		described.ResourceType = kmsg.ConfigResourceTypeGroupConfig
		described.ResourceName = shareGroup
		described.ConfigNames = []string{setting.Name}
		describe.Resources = append(describe.Resources, described)
		response, err := describe.RequestWith(ctx, admin)
		if err != nil {
			return err
		}
		for _, r := range response.Resources {
			for _, c := range r.Configs {
				if c.Name == setting.Name && c.Value != nil && *c.Value == reset {
					return nil
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("share.auto.offset.reset of %s isn't %s after 30s", shareGroup, reset)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func newKafkaClient(ctx context.Context, brokers []string, group string, topics ...string) (*KafkaClient, error) {
	ctxt := "KafkaClient-NewKafkaClient"
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.AllowAutoTopicCreation(),
		kgo.ConsumeTopics(topics...),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		// without brokers a publish ends with an error instead of waiting for them
		kgo.RecordDeliveryTimeout(models.KafkaPublishTimeout),
		// also for a record that may have reached them: it could arrive twice, but a job runs only once (jobs.status)
		kgo.AllowIdempotentProduceCancellation(),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrNewClient")
		return nil, helper.Unexpected(err)
	}
	return &KafkaClient{client: client}, nil
}

func (s *KafkaClient) Ping(ctx context.Context) (err error) {
	ctxt := "KafkaClient-Ping"
	ctx, cancel := context.WithTimeout(ctx, models.KafkaPublishTimeout)
	defer cancel()
	if err = s.client.Ping(ctx); err != nil {
		helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrPing")
		err = helper.Unexpected(err)
	}
	return
}

// Publish sends each payload to the topic it names. It answers an error when the brokers did not store all of them
// within models.KafkaPublishTimeout.
func (s *KafkaClient) Publish(ctx context.Context, request ...models.TopicPayload) (err error) {
	return s.publish(ctx, "", request...)
}

// PublishTo sends the payloads to topic (a retry or dead-letter topic), which they don't name
func (s *KafkaClient) PublishTo(ctx context.Context, topic string, request ...models.TopicPayload) (err error) {
	return s.publish(ctx, topic, request...)
}

func (s *KafkaClient) publish(ctx context.Context, topic string, request ...models.TopicPayload) error {
	ctxt := "KafkaClient-Publish"
	if len(request) == 0 {
		return nil
	}
	now := time.Now()
	records := make([]*kgo.Record, len(request))
	for i, message := range request {
		payload, err := json.Marshal(message)
		if err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrMarshal")
			return helper.Unexpected(err)
		}
		records[i] = &kgo.Record{
			Topic: cmp.Or(topic, message.Topic.String()),
			Value: payload,
		}
	}
	// a little more than the delivery timeout, for its own error to arrive
	ctx, cancel := context.WithTimeout(ctx, models.KafkaPublishTimeout+2*time.Second)
	defer cancel()
	results := s.client.ProduceSync(ctx, records...)
	if err := results.FirstErr(); err != nil {
		if errors.Is(err, kerr.UnknownTopicID) || errors.Is(err, kerr.UnknownTopicOrPartition) {
			err = fmt.Errorf("%w: %w", models.ErrKafkaTopicsGone, err)
		}
		err = fmt.Errorf("publish message failed: %w", err)
		helper.Log(ctx, slog.LevelWarn, err.Error(), ctxt, "ErrProduceSync")
		return helper.Unexpected(err)
	}
	for _, result := range results {
		record := result.Record
		helper.Log(ctx, slog.LevelInfo, helper.Sprintf("published message to topic %s[%d]@%d: %s in %s", record.Topic, record.Partition, record.Offset, record.Value, time.Since(now)), ctxt, "")
	}
	return nil
}

func (s *KafkaClient) PollFetches(ctx context.Context) kgo.Fetches {
	return s.client.PollFetches(ctx)
}

// Share tells whether the client is a share group member (NewKafkaShareClient)
func (s *KafkaClient) Share() bool {
	return s.share
}

// Ack acknowledges a share group record: kgo.AckAccept once handled (or moved to a retry topic), kgo.AckReject for
// one that can't be handled ever, kgo.AckRelease to hand it to another member
func (s *KafkaClient) Ack(record *kgo.Record, status kgo.AckStatus) {
	record.Ack(status)
}

// FlushAcks sends the acknowledgements of the records handled, waiting for the brokers
func (s *KafkaClient) FlushAcks(ctx context.Context) (err error) {
	ctxt := "KafkaClient-FlushAcks"
	ctx, cancel := context.WithTimeout(ctx, models.KafkaPublishTimeout)
	defer cancel()
	if err = s.client.FlushAcks(ctx); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrFlushAcks")
		err = helper.Unexpected(err)
	}
	return
}

func (s *KafkaClient) CommitUncommittedOffsets(ctx context.Context) (err error) {
	ctxt := "KafkaClient-CommitUncommittedOffsets"
	ctx, cancel := context.WithTimeout(ctx, models.KafkaPublishTimeout)
	defer cancel()
	if err = s.client.CommitUncommittedOffsets(ctx); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCommitUncommittedOffsets")
		err = helper.Unexpected(err)
	}
	return
}

func (s *KafkaClient) AllowRebalance() {
	s.client.AllowRebalance()
}

// Close leaves the group. A consumer group member stopped between a poll and its AllowRebalance (a retry waiting its
// delay) would block the leave forever: what it holds uncommitted is consumed again by the next member.
func (s *KafkaClient) Close() {
	if !s.share {
		s.client.AllowRebalance()
	}
	s.client.Close()
}

// CloseKafkaClients closes the clients together and waits for them, at most models.KafkaCloseTimeout.
func CloseKafkaClients(clients ...*KafkaClient) {
	ctxt := "KafkaClient-CloseKafkaClients"
	var wg sync.WaitGroup
	for _, client := range clients {
		if client != nil {
			wg.Go(client.Close)
		}
	}
	closed := make(chan struct{})
	go func() {
		wg.Wait()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(models.KafkaCloseTimeout):
		helper.Log(context.Background(), slog.LevelWarn, helper.Sprintf("kafka: leaving the groups takes over %s, stopping without waiting", models.KafkaCloseTimeout), ctxt, "ErrClose")
	}
}
