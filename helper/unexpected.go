package helper

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
)

// unexpectedError is an error that was logged where it happened
type unexpectedError struct {
	error
}

func (q unexpectedError) Unwrap() error {
	return q.error
}

// Unexpected marks an error that Log or Capture just logged: the layers above return it as it is, and LogError doesn't
// log it again. errors.Is and errors.As still see the error inside.
func Unexpected(err error) error {
	if err == nil || isLogged(err) {
		return err
	}
	return unexpectedError{err}
}

// isLogged tells whether err was logged where it happened. Capture doesn't log pgx.ErrNoRows.
func isLogged(err error) bool {
	_, ok := errors.AsType[unexpectedError](err)
	return ok && !errors.Is(err, pgx.ErrNoRows)
}

// LogError logs err as Log does, unless it was logged where it happened (Unexpected). It is for the layer that ends an
// error: a controller, a job or a command.
func LogError(ctx context.Context, err error, context, scope string) {
	if isLogged(err) {
		return
	}
	NewLogger().Log(ctx, slog.LevelError, err.Error(), withCaller(logContext(context, scope))...)
}
