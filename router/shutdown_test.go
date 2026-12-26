package router

import (
	"testing"
	"time"
)

func TestShutdownTimeout(t *testing.T) {
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	if got, err := ShutdownTimeout(); err != nil || got != DefaultShutdownTimeout {
		t.Fatalf("default: %v %v", got, err)
	}
	t.Setenv("SHUTDOWN_TIMEOUT", "45s")
	if got, err := ShutdownTimeout(); err != nil || got != 45*time.Second {
		t.Fatalf("45s: %v %v", got, err)
	}
	for _, value := range []string{"20", "-5s", "0s", "soon"} {
		t.Setenv("SHUTDOWN_TIMEOUT", value)
		if _, err := ShutdownTimeout(); err == nil {
			t.Errorf("%q: no error", value)
		}
	}
}
