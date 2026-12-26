package helper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/roysitumorang/lestari-backend/build"
)

const (
	// errorReportInterval is how long the same error is not reported again.
	errorReportInterval = 15 * time.Minute
	// errorReportsPerHour caps the reports of different errors.
	errorReportsPerHour = 20
	// errorReportQueue is how many reports wait to be sent; more are dropped, never slowing a request down.
	errorReportQueue = 50
	// errorReportTimeout is how long sending one report may take.
	errorReportTimeout = 15 * time.Second
)

// ErrorReporter sends the errors that Capture gets, one report each: what failed, where, and the stack trace. The same
// error is sent once per errorReportInterval with how often it happened in between, so a database that is down does not
// send an email per request.
type ErrorReporter struct {
	send    func(ctx context.Context, subject, message string) error
	queue   chan errorReport
	pending sync.WaitGroup

	mu        sync.Mutex
	seen      map[string]*seenError
	hourStart time.Time
	hourCount int
}

type errorReport struct{ subject, message string }

type seenError struct {
	reportedAt time.Time
	skipped    int
}

// NewErrorReporter starts a reporter that sends its reports with send.
func NewErrorReporter(send func(ctx context.Context, subject, message string) error) *ErrorReporter {
	response := &ErrorReporter{
		send:  send,
		queue: make(chan errorReport, errorReportQueue),
		seen:  map[string]*seenError{},
	}
	go response.run()
	return response
}

func (q *ErrorReporter) run() {
	ctxt := "ErrorReporter-run"
	for report := range q.queue {
		ctx, cancel := context.WithTimeout(context.Background(), errorReportTimeout)
		if err := q.send(ctx, report.subject, report.message); err != nil {
			// only logged: capturing it would report it again
			Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrSend")
		}
		cancel()
		q.pending.Done()
	}
}

// allow tells whether to report an error now, and how often it was skipped since the last report.
func (q *ErrorReporter) allow(key string, now time.Time) (skipped int, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	known := q.seen[key]
	if known != nil && now.Sub(known.reportedAt) < errorReportInterval {
		known.skipped++
		return 0, false
	}
	if now.Sub(q.hourStart) >= time.Hour {
		q.hourStart, q.hourCount = now, 0
		// forget old errors, so the map stays small
		for other, item := range q.seen {
			if now.Sub(item.reportedAt) >= time.Hour {
				delete(q.seen, other)
			}
		}
	}
	if q.hourCount >= errorReportsPerHour {
		return 0, false
	}
	q.hourCount++
	if known != nil {
		skipped = known.skipped
	}
	q.seen[key] = &seenError{reportedAt: now}
	return skipped, true
}

func (q *ErrorReporter) report(err error, details [][2]string, stack string) {
	now := time.Now()
	text := strings.Join(strings.Fields(err.Error()), " ")
	skipped, ok := q.allow(text, now)
	if !ok {
		return
	}
	if skipped > 0 {
		details = append(details, [2]string{"Repeated", fmt.Sprintf("%d more times since the last report", skipped)})
	}
	host, _ := os.Hostname()
	details = append([][2]string{{"Error", err.Error()}}, append(details, [][2]string{
		{"Time", now.In(Location).Format(time.RFC3339)},
		{"Service", strings.TrimSpace(build.AppName + " " + build.Version + " " + build.Commit)},
		{"Host", host},
	}...)...)
	var sb strings.Builder
	for _, detail := range details {
		if detail[1] != "" {
			_, _ = fmt.Fprintf(&sb, "%s: %s\n", detail[0], detail[1])
		}
	}
	_, _ = fmt.Fprintf(&sb, "\nStack trace:\n%s", stack)
	subject := []rune(fmt.Sprintf("[%s] %s", build.AppName, text))
	if len(subject) > 120 {
		subject = append(subject[:119], '…')
	}
	q.pending.Add(1)
	select {
	case q.queue <- errorReport{string(subject), sb.String()}:
	default:
		q.pending.Done()
	}
}

// Flush waits, at most timeout, until every report is sent.
func (q *ErrorReporter) Flush(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		q.pending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

var (
	errorReporterMu sync.RWMutex
	errorReporter   *ErrorReporter
)

// SetErrorReporter makes Capture report errors; nil turns it off.
func SetErrorReporter(reporter *ErrorReporter) {
	errorReporterMu.Lock()
	defer errorReporterMu.Unlock()
	errorReporter = reporter
}

func currentErrorReporter() *ErrorReporter {
	errorReporterMu.RLock()
	defer errorReporterMu.RUnlock()
	return errorReporter
}

// FlushErrorReports waits, at most timeout, for the reports still being sent. Call it before the process exits.
func FlushErrorReports(timeout time.Duration) {
	if reporter := currentErrorReporter(); reporter != nil {
		reporter.Flush(timeout)
	}
}

// isExpected tells whether an error comes from what a user did, not from a fault: a request given up, or a value that
// PostgreSQL refuses and the caller explains (a duplicate, a missing reference, a malformed id).
func isExpected(err error) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pg.Code == "23505" || pg.Code == "23503" || pg.Code == "22P02"
	}
	return false
}

// stackTrace lists the calls that led here, the innermost first, without the skip nearest ones.
func stackTrace(skip int) string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(skip+2, pcs)])
	var sb strings.Builder
	for {
		frame, more := frames.Next()
		if frame.Function != "" {
			_, _ = fmt.Fprintf(&sb, "%s\n\t%s:%d\n", frame.Function, frame.File, frame.Line)
		}
		if !more {
			return sb.String()
		}
	}
}

func caller(skip int) (function, file string) {
	pc, name, line, _ := runtime.Caller(skip + 1)
	if fn := runtime.FuncForPC(pc); fn != nil {
		function = fn.Name()
	}
	return function, fmt.Sprintf("%s:%d", name, line)
}

// CaptureRequest logs and reports an error that ended a request with status 500, whatever it is, unless Capture did
// both where it happened.
func CaptureRequest(ctx context.Context, err error, request, ctxt string) {
	if isLogged(err) && !isExpected(err) {
		return
	}
	fields := append(withCaller(logContext(ctxt, "ErrRequest")), slog.String("request", request))
	NewLogger().Log(ctx, slog.LevelError, err.Error(), fields...)
	if reporter := currentErrorReporter(); reporter != nil && !errors.Is(err, context.Canceled) {
		function, file := caller(1)
		reporter.report(err, [][2]string{{"Request", request}, {"Context", ctxt}, {"Function", function}, {"File", file}}, stackTrace(1))
	}
}

// CapturePanic logs and reports a panic of a request, from the deferred function that recovered it. The stack trace
// starts at the line that panicked.
func CapturePanic(ctx context.Context, value any, request string) {
	stack := stackTrace(1)
	// what comes before the last panic call is the recovering itself
	if i := strings.LastIndex(stack, "runtime.gopanic\n"); i >= 0 {
		stack = stack[i:]
		for range 2 {
			_, stack, _ = strings.Cut(stack, "\n")
		}
		// a nil pointer or a bad index panics from inside the runtime
		for strings.HasPrefix(stack, "runtime.") {
			for range 2 {
				_, stack, _ = strings.Cut(stack, "\n")
			}
		}
	}
	function, rest, _ := strings.Cut(stack, "\n")
	file, _, _ := strings.Cut(strings.TrimSpace(rest), "\n")
	err, ok := value.(error)
	if !ok {
		err = fmt.Errorf("%v", value)
	}
	fields := append(logContext("", "ErrPanic"), slog.String("func", function), slog.String("file", file), slog.String("request", request), slog.String("stack", stack))
	NewLogger().Log(ctx, slog.LevelError, err.Error(), fields...)
	if reporter := currentErrorReporter(); reporter != nil {
		reporter.report(err, [][2]string{{"Panic", "yes"}, {"Request", request}, {"Function", function}, {"File", file}}, stack)
	}
}
