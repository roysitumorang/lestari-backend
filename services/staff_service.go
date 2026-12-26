package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type StaffService interface {
	FindStaffs(ctx context.Context, request *models.StaffFilter) ([]*models.Staff, int64, error)
	FindStaff(ctx context.Context, tx pgx.Tx, request *models.StaffFilter) (*models.Staff, error)
	CreateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff) (*models.Staff, error)
	// UpdateStaff saves a staff member.
	UpdateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff) (*models.Staff, error)
	// DeleteStaffs deletes every staff member of the list or none: a missing id is ErrStaffNotFound.
	DeleteStaffs(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, staffIDs []uuid.UUID, at time.Time) error
	// ResendInvitation sends the invitation again to a staff member who has not signed in yet.
	ResendInvitation(ctx context.Context, storeID, staffID uuid.UUID, subject string, message func(name string) string) error
}

type staffService struct {
	staffRepository repositories.StaffRepository
	sender          Sender
}

func NewStaffService(
	staffRepository repositories.StaffRepository,
	sender Sender,
) StaffService {
	return &staffService{
		staffRepository: staffRepository,
		sender:          sender,
	}
}

func (q *staffService) FindStaffs(ctx context.Context, request *models.StaffFilter) ([]*models.Staff, int64, error) {
	ctxt := "StaffService-FindStaffs"
	response, total, err := q.staffRepository.FindStaffs(ctx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindStaffs")
	}
	return response, total, err
}

func (q *staffService) FindStaff(ctx context.Context, tx pgx.Tx, request *models.StaffFilter) (*models.Staff, error) {
	ctxt := "StaffService-FindStaff"
	response, err := q.staffRepository.FindStaff(ctx, tx, request)
	if err != nil && !errors.Is(err, models.ErrStaffNotFound) {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindStaff")
	}
	return response, err
}

// validate checks the rules of a staff member and hashes the password that was sent.
func (q *staffService) validate(ctx context.Context, tx pgx.Tx, request *models.Staff) (passwordHash string, err error) {
	ctxt := "StaffService-validate"
	v := &helper.Validation{}
	if !strings.Contains(request.Email, "@") {
		v.Add("email", "Enter a valid email.")
	}
	if request.BranchID != nil {
		exists, err := repositories.ReferenceExists(ctx, tx, "branches", "store_id", *request.BranchID, request.StoreID)
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrReferenceExists")
			return "", err
		}
		if !exists {
			v.Add("branch_id", "Not found.")
		}
	}
	if err = v.Err(); err != nil {
		return "", err
	}
	if request.Password != "" {
		if passwordHash, err = middlewares.HashPassword(request.Password); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrHashPassword")
			return "", err
		}
	}
	return passwordHash, err
}

// staffError names the write errors of a staff member.
func staffError(err error) error {
	if errors.Is(err, models.ErrEmailTaken) {
		return helper.Invalid("email", "This email is already registered.")
	}
	return err
}

func (q *staffService) CreateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff) (*models.Staff, error) {
	ctxt := "StaffService-CreateStaff"
	passwordHash, err := q.validate(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	response, err := q.staffRepository.CreateStaff(ctx, tx, request, passwordHash)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateStaff")
	}
	return response, staffError(err)
}

func (q *staffService) UpdateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff) (*models.Staff, error) {
	ctxt := "StaffService-UpdateStaff"
	passwordHash, err := q.validate(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	response, err := q.staffRepository.UpdateStaff(ctx, tx, request, passwordHash)
	if err != nil {
		if !errors.Is(err, models.ErrStaffNotFound) {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUpdateStaff")
		}
		return nil, staffError(err)
	}
	return response, nil
}

func (q *staffService) DeleteStaffs(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, staffIDs []uuid.UUID, at time.Time) error {
	ctxt := "StaffService-DeleteStaffs"
	deleted, err := q.staffRepository.DeleteStaffs(ctx, tx, storeID, staffIDs, at)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDeleteStaffs")
		return err
	}
	if deleted != int64(len(staffIDs)) {
		return models.ErrStaffNotFound
	}
	return nil
}

func (q *staffService) ResendInvitation(ctx context.Context, storeID, staffID uuid.UUID, subject string, message func(name string) string) error {
	ctxt := "StaffService-ResendInvitation"
	staff, err := q.FindStaff(ctx, nil, models.NewStaffFilter().WithStoreIDs(storeID).WithStaffIDs(staffID))
	if err != nil {
		return err
	}
	if staff.Status != models.UserStatusInvited {
		return helper.Conflict("This staff member has already signed in.")
	}
	if err = q.sender.Send(ctx, "email", staff.Email, subject, message(staff.Name)); err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrSend")
		return errNotSent()
	}
	return err
}
