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
			if err := Load().Validate(); (err == nil) != item.valid {
				t.Errorf("valid = %v, want %v (%v)", err == nil, item.valid, err)
			}
		})
	}
}
