package services

import (
	"context"

	"github.com/roysitumorang/lestari-backend/helper"
)

// Sender delivers one-time codes and invitations; config.NewSender creates it.
type Sender interface {
	// Supports tells whether messages can go out over a channel: email, whatsapp or sms.
	Supports(channel string) bool
	Send(ctx context.Context, channel, to, subject, message string) error
}

// errNotSent is the answer when a message could not be handed over for delivery.
func errNotSent() error {
	return helper.NewError(502, "message_not_sent", "The message could not be sent. Please try again in a minute.")
}

// round2 rounds money to two decimals, half away from zero.
func round2(value float64) float64 {
	if value < 0 {
		return -round2(-value)
	}
	return float64(int64(value*100+0.5)) / 100
}
