package config

import "github.com/roysitumorang/lestari-backend/externals"

// NewSender creates the client that delivers one-time codes and invitations. A real provider goes in here: a client in
// package externals with the method of services.Sender, created from its environment variables.
func NewSender() *externals.LogSender {
	return externals.NewLogSender()
}
