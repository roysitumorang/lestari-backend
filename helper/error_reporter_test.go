package helper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type outbox struct {
	sync.Mutex
	subjects, messages []string
	err                error
}

func (q *outbox) send(_ context.Context, subject, message string) error {
	q.Lock()
	defer q.Unlock()
	q.subjects, q.messages = append(q.subjects, subject), append(q.messages, message)
	return q.err
}

func (q *outbox) count() int {
	q.Lock()
	defer q.Unlock()
	return len(q.subjects)
}

func startReporter(t *testing.T, box *outbox) *ErrorReporter {
	t.Helper()
	reporter := NewErrorReporter(box.send)
	SetErrorReporter(reporter)
	t.Cleanup(func() { SetErrorReporter(nil) })
	return reporter
}

func TestCaptureReports(t *testing.T) {
	box := &outbox{err: errors.New("mail is down")} // a failing send must not report itself
	reporter := startReporter(t, box)
	ctx := t.Context()
	for range 100 {
		Capture(ctx, slog.LevelError, errors.New("disk full"), "Test-Capture", "ErrWrite")
	}
	for _, expected := range []error{
		nil,
		pgx.ErrNoRows,
		fmt.Errorf("query: %w", context.Canceled),
		&pgconn.PgError{Code: "23505", Message: "duplicate"},
		&pgconn.PgError{Code: "22P02", Message: "malformed"},
	} {
		Capture(ctx, slog.LevelError, expected, "Test-Capture", "")
	}
	Capture(ctx, slog.LevelWarn, errors.New("only a warning"), "Test-Capture", "")
	Log(ctx, slog.LevelError, "only logged", "Test-Capture", "")
	reporter.Flush(time.Second)
	if box.count() != 1 {
		t.Fatalf("%d reports: %q", box.count(), box.subjects)
	}
	if box.subjects[0] != "[lestari] disk full" {
		t.Errorf("subject: %q", box.subjects[0])
	}
	for _, want := range []string{"Error: disk full", "Context: Test-Capture", "Scope: ErrWrite", "helper.TestCaptureReports", "error_reporter_test.go:", "Stack trace:\ngithub.com/roysitumorang/lestari-backend/helper.TestCaptureReports\n"} {
		if !strings.Contains(box.messages[0], want) {
			t.Errorf("no %q in:\n%s", want, box.messages[0])
		}
	}
	// an unexplained duplicate that ended a request is a fault
	CaptureRequest(ctx, &pgconn.PgError{Code: "23505", Message: "duplicate"}, "POST /sales", "Test")
	reporter.Flush(time.Second)
	if box.count() != 2 || !strings.Contains(box.messages[1], "Request: POST /sales") {
		t.Errorf("request: %q", box.messages[1:])
	}
}

func TestErrorReporterLimits(t *testing.T) {
	q := &ErrorReporter{seen: map[string]*seenError{}}
	now := time.Now()
	if _, ok := q.allow("a", now); !ok {
		t.Error("first")
	}
	for range 3 {
		if _, ok := q.allow("a", now.Add(time.Minute)); ok {
			t.Error("repeated too soon")
		}
	}
	if skipped, ok := q.allow("a", now.Add(errorReportInterval)); !ok || skipped != 3 {
		t.Errorf("after the interval: %d %v", skipped, ok)
	}
	allowed := 0
	for i := range 100 {
		if _, ok := q.allow(strconv.Itoa(i), now.Add(20*time.Minute)); ok {
			allowed++
		}
	}
	if allowed != errorReportsPerHour-2 {
		t.Errorf("%d different errors in the hour", allowed)
	}
	if _, ok := q.allow("later", now.Add(3*time.Hour)); !ok || len(q.seen) != 1 {
		t.Errorf("next hour: %v, %d remembered", ok, len(q.seen))
	}
}

func explode(list []int) int { return list[5] }

func TestCapturePanic(t *testing.T) {
	box := &outbox{}
	reporter := startReporter(t, box)
	func() {
		defer func() { CapturePanic(t.Context(), recover(), "GET /boom") }()
		explode(nil)
	}()
	reporter.Flush(time.Second)
	if box.count() != 1 || !strings.Contains(box.messages[0], "Stack trace:\ngithub.com/roysitumorang/lestari-backend/helper.explode") || !strings.Contains(box.messages[0], "Request: GET /boom") {
		t.Errorf("panic: %q", box.messages)
	}
}
