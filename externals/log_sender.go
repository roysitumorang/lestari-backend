// Package externals holds the clients of the services outside this one. Package config creates them from the environment.
package externals

import (
	"context"
	"log/slog"

	"github.com/roysitumorang/lestari-backend/helper"
)

// LogSender writes outgoing messages to the log. It stands in for KIRIM.EMAIL during development.
type LogSender struct{}

func NewLogSender() *LogSender {
	return &LogSender{}
}

// Supports tells whether messages can go out over a channel: the log takes all of them.
func (q *LogSender) Supports(string) bool {
	return true
}

// Send writes a message to the log
func (q *LogSender) Send(ctx context.Context, channel, to, subject, message string) error {
	ctxt := "LogSender-Send"
	helper.Log(ctx, slog.LevelInfo, helper.Sprintf("outgoing %s to %s (no provider configured): %s: %s", channel, to, subject, message), ctxt, "")
	return nil
}
