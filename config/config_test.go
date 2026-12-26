package config

import (
	"strings"
	"testing"
)

func TestValidateJWTSecret(t *testing.T) {
	good := strings.Repeat("0123456789abcdef", 4)
	for _, item := range []struct {
		name, env, secret string
		valid             bool
	}{
		{"production, not set", "production", "", false},
		{"production, built-in default", "production", "change-me-in-production", false},
		{"production, old sample", "production", "change-me-to-a-long-random-string", false},
		{"production, placeholder in capitals", "production", "CHANGE-ME-to-a-long-random-string", false},
		{"production, 31 characters", "production", good[:31], false},
		{"production, padded with spaces", "production", good[:10] + strings.Repeat(" ", 40), false},
		{"production, 32 characters", "production", good[:32], true},
		{"production, openssl rand -hex 32", "production", good, true},
		{"development, not set", "development", "", true},
	} {
		t.Run(item.name, func(t *testing.T) {
			t.Setenv("ENV", item.env)
			t.Setenv("JWT_SECRET", item.secret)
			t.Setenv("KAFKA_BROKERS", "localhost:9092")
			if err := Load().Validate(); (err == nil) != item.valid {
				t.Errorf("valid = %v, want %v (%v)", err == nil, item.valid, err)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	keys := []string{"KIRIMEMAIL_USERNAME", "KIRIMEMAIL_TOKEN", "KIRIMEMAIL_DOMAIN", "KIRIMEMAIL_FROM", "ERROR_REPORT_EMAIL"}
	for _, item := range []struct {
		values [5]string
		ok     bool
	}{
		{[5]string{}, true},
		{[5]string{"user", "token", "lestari.example", "", "dev@example.com"}, true},
		{[5]string{"user", "token", "lestari.example", "", ""}, true},
		{[5]string{"user", "", "lestari.example", "", ""}, false},
		{[5]string{"user", "token", "lestari.example", "nobody", ""}, false},
		{[5]string{"", "", "", "", "dev@example.com"}, false},
		{[5]string{"user", "token", "lestari.example", "", "dev"}, false},
	} {
		for i, key := range keys {
			t.Setenv(key, item.values[i])
		}
		t.Setenv("ENV", "development")
		t.Setenv("KAFKA_BROKERS", "localhost:9092")
		cfg := Load()
		if err := cfg.Validate(); (err == nil) != item.ok {
			t.Errorf("%v: %v", item.values, err)
		}
		if reporter := NewErrorReporter(cfg); (reporter != nil) != (item.ok && item.values[4] != "") && item.values[4] != "dev" {
			t.Errorf("%v: reporter %v", item.values, reporter != nil)
		}
	}
}

func TestValidateKafka(t *testing.T) {
	for _, item := range []struct {
		driver, brokers, consumer, workers string
		ok                                 bool
	}{
		{"", "localhost:9092", "", "", true},
		{"kafka", "a:9092, b:9092", "share", "8", true},
		{"", "", "", "", false},
		{"postgres", "", "", "", true},
		{"redis", "localhost:9092", "", "", false},
		{"kafka", "localhost:9092", "shared", "", false},
		{"kafka", "localhost:9092", "share", "21", false},
	} {
		t.Setenv("ENV", "development")
		t.Setenv("JOB_QUEUE_DRIVER", item.driver)
		t.Setenv("KAFKA_BROKERS", item.brokers)
		t.Setenv("KAFKA_CONSUMER", item.consumer)
		t.Setenv("KAFKA_SHARE_WORKERS", item.workers)
		if err := Load().Validate(); (err == nil) != item.ok {
			t.Errorf("%+v: %v", item, err)
		}
	}
}
