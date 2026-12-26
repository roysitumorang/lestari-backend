// Package externals holds the clients of the services outside this one. Package config creates them from the environment.
package externals

import (
	"context"
	"log/slog"

	"github.com/roysitumorang/lestari-backend/helper"
)

// LogSender writes outgoing messages to the log. It stands in for an SMS, WhatsApp or e-mail provider.
type LogSender struct{}

func NewLogSender() *LogSender {
	return &LogSender{}
}

// Send writes a message to the log
func (q *LogSender) Send(ctx context.Context, channel, to, message string) error {
	ctxt := "LogSender-Send"
	helper.Log(ctx, slog.LevelInfo, helper.Sprintf("outgoing %s to %s (no provider configured): %s", channel, to, message), ctxt, "")
	return nil
}
