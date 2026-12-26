package services

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/export"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

// ShiftService opens and closes cashier shifts and keeps their expenses.
type ShiftService interface {
	FindShifts(ctx context.Context, request *models.ShiftFilter) ([]*models.Shift, int64, error)
	FindShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (*models.Shift, error)
	OpenShift(ctx context.Context, tx pgx.Tx, branchID, cashierID uuid.UUID, request *models.ShiftOpenRequest, at time.Time) (*models.Shift, error)
	// AddExpense records something paid from the drawer of an open shift and returns the shift with its totals.
	AddExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, request *models.ShiftExpenseRequest, at time.Time) (*models.Shift, error)
	// DeleteExpense removes an expense of an open shift and returns the shift with its totals.
	DeleteExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID, expenseID uuid.UUID) (*models.Shift, error)
	// CloseShift closes an open shift and returns it with its totals.
	CloseShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, request *models.ShiftCloseRequest, at time.Time) (*models.Shift, error)
}

type shiftService struct {
	shiftRepository repositories.ShiftRepository
}

func NewShiftService(
	shiftRepository repositories.ShiftRepository,
) ShiftService {
	return &shiftService{
		shiftRepository: shiftRepository,
	}
}

func (q *shiftService) FindShifts(ctx context.Context, request *models.ShiftFilter) ([]*models.Shift, int64, error) {
	ctxt := "ShiftService-FindShifts"
	response, total, err := q.shiftRepository.FindShifts(ctx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindShifts")
	}
	return response, total, err
}

func (q *shiftService) FindShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (*models.Shift, error) {
	ctxt := "ShiftService-FindShift"
	response, err := q.shiftRepository.FindShift(ctx, tx, branchID, shiftID)
	if err != nil && !errors.Is(err, models.ErrShiftNotFound) {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindShift")
	}
	return response, err
}

// checkDenominations makes sure counted notes and coins add up to an amount of cash. It returns them largest first,
// without the ones that were not there.
func checkDenominations(v *helper.Validation, key string, denominations []*models.Denomination, cash float64) []*models.Denomination {
	response := []*models.Denomination{}
	var total int64
	for _, item := range denominations {
		if item == nil || item.Quantity == 0 && slices.Contains(models.Denominations, item.Value) {
			continue
		}
		if !slices.Contains(models.Denominations, item.Value) {
			v.Add(key, "There is no note or coin of {value}.", "value", export.Thousands(float64(item.Value)))
			return response
		}
		if item.Quantity < 0 || item.Quantity > 1000000 {
			v.Add(key, "The number of notes or coins is invalid.")
			return response
		}
		if slices.ContainsFunc(response, func(other *models.Denomination) bool { return other.Value == item.Value }) {
			v.Add(key, "The note or coin of {value} is listed twice.", "value", export.Thousands(float64(item.Value)))
			return response
		}
		total += item.Value * item.Quantity
		response = append(response, item)
	}
	if round2(cash) != float64(total) {
		v.Add(key, "The notes and coins add up to {total}, not {cash}.", "total", export.Thousands(float64(total)), "cash", export.Thousands(cash))
	}
	slices.SortFunc(response, func(a, b *models.Denomination) int { return cmp.Compare(b.Value, a.Value) })
	return response
}

// checkExpense makes sure an expense says how much and for what.
func checkExpense(v *helper.Validation, amount float64, description string) {
	if amount <= 0 {
		v.Add("amount", "Enter an amount above 0.")
	}
	if strings.TrimSpace(description) == "" {
		v.Add("description", "Required")
	}
}

// needsReason tells whether counted cash that is not the expected cash is missing its explanation.
func needsReason(v *helper.Validation, actual, expected float64, reason string) {
	if difference := round2(actual - expected); difference != 0 && strings.TrimSpace(reason) == "" {
		v.Add("difference_reason", "The counted cash differs from the expected cash by {amount}. Write the reason.", "amount", export.Thousands(difference))
	}
}

// shiftOfRecord turns the shift errors of a sale or a refund into responses.
func shiftOfRecord(err error) error {
	if errors.Is(err, models.ErrShiftNotFound) {
		return helper.Invalid("shift_id", "Shift not found.")
	}
	if errors.Is(err, models.ErrShiftClosed) {
		return helper.Invalid("shift_id", "The shift is already closed.")
	}
	return err
}

func (q *shiftService) OpenShift(ctx context.Context, tx pgx.Tx, branchID, cashierID uuid.UUID, request *models.ShiftOpenRequest, at time.Time) (*models.Shift, error) {
	ctxt := "ShiftService-OpenShift"
	v := &helper.Validation{}
	request.OpeningDenominations = checkDenominations(v, "opening_denominations", request.OpeningDenominations, request.OpeningCash)
	if err := v.Err(); err != nil {
		return nil, err
	}
	// the drawer stays locked, so two requests cannot both find it free
	exists, err := q.shiftRepository.LockCashDrawer(ctx, tx, branchID, request.CashDrawerID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrLockCashDrawer")
		return nil, err
	}
	if !exists {
		return nil, helper.Invalid("cash_drawer_id", "Cash drawer not found.")
	}
	open, err := q.shiftRepository.HasOpenShift(ctx, tx, request.CashDrawerID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrHasOpenShift")
		return nil, err
	}
	if open {
		return nil, helper.Conflict("This cash drawer already has an open shift.")
	}
	shiftID, err := q.shiftRepository.CreateShift(ctx, tx, branchID, cashierID, request, at)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateShift")
		return nil, err
	}
	return q.FindShift(ctx, tx, branchID, shiftID)
}

func (q *shiftService) AddExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, request *models.ShiftExpenseRequest, at time.Time) (*models.Shift, error) {
	ctxt := "ShiftService-AddExpense"
	v := &helper.Validation{}
	checkExpense(v, request.Amount, request.Description)
	if err := v.Err(); err != nil {
		return nil, err
	}
	if err := q.shiftRepository.LockOpenShift(ctx, tx, branchID, shiftID); err != nil {
		return nil, err
	}
	request.Description = strings.TrimSpace(request.Description)
	if err := q.shiftRepository.CreateExpense(ctx, tx, branchID, shiftID, at.In(helper.Location).Format(time.DateOnly), request, at); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateExpense")
		return nil, err
	}
	return q.FindShift(ctx, tx, branchID, shiftID)
}

func (q *shiftService) DeleteExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID, expenseID uuid.UUID) (*models.Shift, error) {
	ctxt := "ShiftService-DeleteExpense"
	if err := q.shiftRepository.LockOpenShift(ctx, tx, branchID, shiftID); err != nil {
		return nil, err
	}
	deleted, err := q.shiftRepository.DeleteExpense(ctx, tx, shiftID, expenseID)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDeleteExpense")
		return nil, err
	}
	if !deleted {
		return nil, models.ErrShiftExpenseNotFound
	}
	return q.FindShift(ctx, tx, branchID, shiftID)
}

func (q *shiftService) CloseShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, request *models.ShiftCloseRequest, at time.Time) (*models.Shift, error) {
	ctxt := "ShiftService-CloseShift"
	// waits for the sales, refunds and expenses being saved, and keeps new ones out
	if err := q.shiftRepository.LockOpenShift(ctx, tx, branchID, shiftID); err != nil {
		return nil, err
	}
	shift, err := q.FindShift(ctx, tx, branchID, shiftID)
	if err != nil {
		return nil, err
	}
	v := &helper.Validation{}
	request.ClosingDenominations = checkDenominations(v, "closing_denominations", request.ClosingDenominations, request.ActualCash)
	if len(v.Fields) == 0 {
		needsReason(v, request.ActualCash, shift.ExpectedCash, request.DifferenceReason)
	}
	if err = v.Err(); err != nil {
		return nil, err
	}
	if request.DifferenceReason = strings.TrimSpace(request.DifferenceReason); round2(request.ActualCash-shift.ExpectedCash) == 0 {
		request.DifferenceReason = ""
	}
	if err = q.shiftRepository.CloseShift(ctx, tx, shiftID, request, at); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCloseShift")
		return nil, err
	}
	return q.FindShift(ctx, tx, branchID, shiftID)
}
