package helper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestLogError(t *testing.T) {
	NewLogger()
	saved := logger
	defer func() { logger = saved }()
	var buffer bytes.Buffer
	logger = slog.New(slog.NewJSONHandler(&buffer, nil))
	ctx, cause := context.Background(), errors.New("connection lost")

	marked := Unexpected(cause)
	for _, err := range []error{marked, Unexpected(marked), fmt.Errorf("save: %w", marked)} {
		if LogError(ctx, err, "TaxController-Create", "ErrCreateTax"); buffer.Len() > 0 {
			t.Errorf("%v was logged again: %s", err, buffer.String())
		}
		if !errors.Is(err, cause) {
			t.Errorf("%v lost its cause", err)
		}
	}
	if Unexpected(nil) != nil {
		t.Error("Unexpected(nil) isn't nil")
	}
	// Capture leaves pgx.ErrNoRows out, so nothing logged it yet
	for _, err := range []error{cause, Unexpected(pgx.ErrNoRows)} {
		buffer.Reset()
		LogError(ctx, err, "TaxController-Create", "ErrCreateTax")
		for _, want := range []string{err.Error(), `"context":"TaxController-Create"`, `"scope":"ErrCreateTax"`, "unexpected_test.go", `"line":`, "TestLogError"} {
			if !strings.Contains(buffer.String(), want) {
				t.Errorf("%q isn't in %s", want, buffer.String())
			}
		}
	}
}
