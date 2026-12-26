package services

import (
	"context"
	"log/slog"

	"github.com/roysitumorang/lestari-backend/helper"
)

// Sender delivers one-time codes and messages. The default implementation only logs them; plug an SMS,
// WhatsApp or e-mail provider in here.
type Sender interface {
	Send(ctx context.Context, channel, to, message string) error
}

// LogSender writes outgoing messages to the log.
type LogSender struct{}

func (LogSender) Send(ctx context.Context, channel, to, message string) error {
	helper.Log(ctx, slog.LevelInfo, helper.Sprintf("outgoing %s to %s (no provider configured): %s", channel, to, message), "LogSender-Send", "")
	return nil
}

// round2 rounds money to two decimals, half away from zero.
func round2(value float64) float64 {
	if value < 0 {
		return -round2(-value)
	}
	return float64(int64(value*100+0.5)) / 100
}
