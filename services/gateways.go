package services

import "context"

// Sender delivers one-time codes and invitations; config.NewSender creates it.
type Sender interface {
	Send(ctx context.Context, channel, to, message string) error
}

// round2 rounds money to two decimals, half away from zero.
func round2(value float64) float64 {
	if value < 0 {
		return -round2(-value)
	}
	return float64(int64(value*100+0.5)) / 100
}
