package config

import (
	"context"
	"time"

	"github.com/roysitumorang/lestari-backend/externals"
	"github.com/roysitumorang/lestari-backend/helper"
)

// kirimEmailTimeout is how long handing over one email may take.
const kirimEmailTimeout = 10 * time.Second

// Sender delivers one-time codes, invitations and error reports.
type Sender interface {
	Supports(channel string) bool
	Send(ctx context.Context, channel, to, subject, message string) error
}

// NewSender creates the client that sends messages: KIRIM.EMAIL, or the log without an account there.
func NewSender(cfg Config) Sender {
	account := cfg.KirimEmail
	if !account.IsSet() {
		return externals.NewLogSender()
	}
	return externals.NewKirimEmailClient(account.BaseURL, account.Username, account.Token, account.Domain, account.From, account.FromName, kirimEmailTimeout)
}

// NewErrorReporter creates what emails the errors of the server to ERROR_REPORT_EMAIL; nil without that address or an
// account to send with.
func NewErrorReporter(cfg Config) *helper.ErrorReporter {
	if cfg.ErrorReportEmail == "" || !cfg.KirimEmail.IsSet() {
		return nil
	}
	sender := NewSender(cfg)
	return helper.NewErrorReporter(func(ctx context.Context, subject, message string) error {
		return sender.Send(ctx, "email", cfg.ErrorReportEmail, subject, message)
	})
}
