package models

import (
	"testing"
	"time"
	"uuid"
)

func TestJobRetryDelay(t *testing.T) {
	for attempts, want := range map[int]time.Duration{
		0: 10 * time.Second,
		1: 10 * time.Second,
		2: 40 * time.Second,
		3: 90 * time.Second,
		4: 160 * time.Second,
	} {
		if got := JobRetryDelay(attempts); got != want {
			t.Errorf("JobRetryDelay(%d) = %s, want %s", attempts, got, want)
		}
	}
}

func TestJobTopicPayload(t *testing.T) {
	id := uuid.New()
	job := Job{ID: id, Kind: JobKindStockRecalculate}
	if got := job.TopicPayload(); got.Topic != TopicJob || got.Event != JobKindStockRecalculate || got.ID != id {
		t.Errorf("TopicPayload() = %+v", got)
	}
}

func TestKafkaRetryTopic(t *testing.T) {
	if got := KafkaRetryTopic(1); got != "lestari-job-retry-1" {
		t.Errorf("KafkaRetryTopic(1) = %s", got)
	}
	if got := KafkaRetryTopic(JobMaxAttempts - 1); got != "lestari-job-retry-4" {
		t.Errorf("KafkaRetryTopic(JobMaxAttempts-1) = %s", got)
	}
}

func TestParseKafkaShareWorkers(t *testing.T) {
	for value, want := range map[string]int{"": DefaultKafkaShareWorkers, "1": 1, "8": 8, "20": 20} {
		if got, err := ParseKafkaShareWorkers(value); err != nil || got != want {
			t.Errorf("ParseKafkaShareWorkers(%q) = %d, %v; want %d", value, got, err, want)
		}
	}
	for _, value := range []string{"0", "-1", "21", "four", " 4"} {
		if _, err := ParseKafkaShareWorkers(value); err == nil {
			t.Errorf("ParseKafkaShareWorkers(%q) took it", value)
		}
	}
}
