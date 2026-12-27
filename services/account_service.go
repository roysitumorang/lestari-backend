package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

// recoveryCodeCount is how many recovery codes turning two-step verification on hands out.
const recoveryCodeCount = 8

type AccountService interface {
	FindProfile(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*models.Profile, error)
	// UpdateProfile replaces the editable attributes.
	UpdateProfile(ctx context.Context, tx pgx.Tx, userID uuid.UUID, request *models.ProfileRequest, at time.Time) (*models.Profile, error)
	// CheckPassword tells whether password is the user's password.
	CheckPassword(ctx context.Context, userID uuid.UUID, password string) (bool, error)
	// SendOTP creates a code for a purpose and sends message(code) over a channel.
	SendOTP(ctx context.Context, userID uuid.UUID, purpose, email string, at time.Time, subject string, message func(code string) string) error
	// FindEmail returns the address a code is sent to.
	FindEmail(ctx context.Context, userID uuid.UUID) (string, error)
	// CheckOTP consumes a code of a purpose; a wrong or expired one is a validation error of `field`.
	CheckOTP(ctx context.Context, userID uuid.UUID, purpose, code, field string, at time.Time) error
	// SetupTwoFactor creates the secret of an authenticator app; it takes effect once a code confirms it.
	SetupTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, email string) (*models.TwoFactorSetup, error)
	EnableTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, code string, at time.Time) (*models.TwoFactorResponse, error)
	DisableTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, password string, at time.Time) error
	RequestDeactivation(ctx context.Context, tx pgx.Tx, storeID, userID uuid.UUID, at time.Time) (*models.DeactivationRequest, error)
}

type accountService struct {
	userRepository repositories.UserRepository
	otpService     OTPService
	sender         Sender
}

func NewAccountService(
	userRepository repositories.UserRepository,
	otpService OTPService,
	sender Sender,
) AccountService {
	return &accountService{
		userRepository: userRepository,
		otpService:     otpService,
		sender:         sender,
	}
}

func (q *accountService) FindProfile(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*models.Profile, error) {
	response, err := q.userRepository.FindProfile(ctx, tx, userID)
	return response, err
}

// optional turns an empty text into NULL.
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (q *accountService) UpdateProfile(ctx context.Context, tx pgx.Tx, userID uuid.UUID, request *models.ProfileRequest, at time.Time) (*models.Profile, error) {
	profile, err := q.userRepository.FindProfile(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	profile.Name = request.Name
	profile.Username = optional(request.Username)
	profile.AvatarURL = optional(request.AvatarURL)
	profile.BirthYear = request.BirthYear
	profile.Gender = optional(request.Gender)
	profile.Address = optional(request.Address)
	profile.Phone = optional(request.Phone)
	profile.Notifications = request.Notifications
	profile.UpdatedAt = at
	response, err := q.userRepository.UpdateProfile(ctx, tx, profile)
	return response, err
}

func (q *accountService) CheckPassword(ctx context.Context, userID uuid.UUID, password string) (bool, error) {
	passwordHash, err := q.userRepository.FindPasswordHash(ctx, userID)
	if err != nil {
		return false, err
	}
	return middlewares.CheckPassword(passwordHash, password), nil
}

func (q *accountService) SendOTP(ctx context.Context, userID uuid.UUID, purpose, email string, at time.Time, subject string, message func(code string) string) error {
	ctxt := "AccountService-SendOTP"
	code, err := q.otpService.CreateOTP(ctx, userID, purpose, at)
	if errors.Is(err, models.ErrOTPTooSoon) {
		return helper.NewError(429, "too_many_requests", "Please wait a minute before requesting another code.")
	}
	if err != nil {
		return err
	}
	if err = q.sender.Send(ctx, email, subject, message(code)); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrSend")
		return errNotSent()
	}
	return nil
}

func (q *accountService) CheckOTP(ctx context.Context, userID uuid.UUID, purpose, code, field string, at time.Time) error {
	ctxt := "AccountService-CheckOTP"
	err := q.otpService.CheckOTP(ctx, userID, purpose, code, at)
	switch {
	case errors.Is(err, models.ErrOTPExpired):
		return helper.Invalid(field, "The code has expired. Request a new one.")
	case errors.Is(err, models.ErrOTPIncorrect):
		return helper.Invalid(field, "The code is incorrect.")
	case err != nil:
		helper.LogError(ctx, err, ctxt, "ErrCheckOTP")
	}
	return err
}

func (q *accountService) FindEmail(ctx context.Context, userID uuid.UUID) (string, error) {
	response, err := q.userRepository.FindEmail(ctx, userID)
	return response, err
}

func (q *accountService) SetupTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, email string) (*models.TwoFactorSetup, error) {
	secret := middlewares.NewTOTPSecret()
	if err := q.userRepository.SetPendingTwoFactor(ctx, tx, userID, secret); err != nil {
		return nil, err
	}
	response := &models.TwoFactorSetup{
		Secret:     secret,
		OTPAuthURL: middlewares.OTPAuthURL("Lestari", email, secret),
	}
	if code, err := qrcode.New(response.OTPAuthURL, qrcode.Medium); err == nil {
		response.QRCodeSVG = qrSVG(code.Bitmap())
	}
	return response, nil
}

// qrSVG draws a QR code as an SVG image of one unit per module.
func qrSVG(modules [][]bool) string {
	var sb strings.Builder
	_, _ = sb.WriteString(helper.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><path fill="#000" d="`, len(modules), len(modules)))
	for y, row := range modules {
		for x, dark := range row {
			if dark {
				_, _ = sb.WriteString(helper.Sprintf("M%d %dh1v1h-1z", x, y))
			}
		}
	}
	_, _ = sb.WriteString(`"/></svg>`)
	return sb.String()
}

func (q *accountService) EnableTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, code string, at time.Time) (*models.TwoFactorResponse, error) {
	pending, err := q.userRepository.FindPendingTwoFactor(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if pending == nil {
		return nil, helper.BadRequest("Start the setup first.")
	}
	if !middlewares.VerifyTOTP(*pending, code) {
		return nil, helper.Invalid("code", "The code is incorrect.")
	}
	response := &models.TwoFactorResponse{Enabled: true, RecoveryCodes: make([]string, recoveryCodeCount)}
	hashes := make([]string, recoveryCodeCount)
	for i := range response.RecoveryCodes {
		response.RecoveryCodes[i] = middlewares.RandomToken(4)
		hashes[i] = middlewares.SHA256(response.RecoveryCodes[i])
	}
	if err = q.userRepository.EnableTwoFactor(ctx, tx, userID, hashes, at); err != nil {
		return nil, err
	}
	return response, nil
}

func (q *accountService) DisableTwoFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, password string, at time.Time) error {
	ctxt := "AccountService-DisableTwoFactor"
	correct, err := q.CheckPassword(ctx, userID, password)
	if err != nil {
		return err
	}
	if !correct {
		return helper.Invalid("password", "Password is incorrect.")
	}
	if err = q.userRepository.DisableTwoFactor(ctx, tx, userID, at); err != nil {
		helper.LogError(ctx, err, ctxt, "ErrDisableTwoFactor")
	}
	return err
}

func (q *accountService) RequestDeactivation(ctx context.Context, tx pgx.Tx, storeID, userID uuid.UUID, at time.Time) (*models.DeactivationRequest, error) {
	response, err := q.userRepository.CreateDeactivationRequest(ctx, tx, storeID, userID, at)
	return response, err
}
