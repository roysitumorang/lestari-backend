package repositories

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

type ShiftRepository interface {
	FindShifts(ctx context.Context, request *models.ShiftFilter) ([]*models.Shift, int64, error)
	// FindShift returns a shift with its expenses and its sales per payment method.
	FindShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (*models.Shift, error)
	// LockCashDrawer locks a cash drawer of the branch until the transaction ends and tells whether there is one.
	LockCashDrawer(ctx context.Context, tx pgx.Tx, branchID, cashDrawerID uuid.UUID) (bool, error)
	HasOpenShift(ctx context.Context, tx pgx.Tx, cashDrawerID uuid.UUID) (bool, error)
	CreateShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.ShiftOpenRequest, at time.Time) (uuid.UUID, error)
	// LockOpenShift locks a shift until the transaction ends: ErrShiftNotFound without one, ErrShiftClosed when it is
	// already closed.
	LockOpenShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) error
	CreateExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, entryDate string, request *models.ShiftExpenseRequest, at time.Time) error
	// DeleteExpense tells whether the shift had this expense.
	DeleteExpense(ctx context.Context, tx pgx.Tx, shiftID, expenseID uuid.UUID, deletion *models.Deletion) (bool, error)
	CloseShift(ctx context.Context, tx pgx.Tx, shiftID uuid.UUID, request *models.ShiftCloseRequest, at time.Time) error
}

type shiftRepository struct {
	base
}

func NewShiftRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) ShiftRepository {
	return &shiftRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

const (
	shiftColumns = `t.id
		, t.opened_at
		, t.closed_at
		, t.cash_drawer_id
		, t.created_by AS cashier_id
		, d.name AS cash_drawer_name
		, u.name AS cashier_name
		, t.opening_cash
		, t.opening_denominations
		, c.sales AS cash_sales
		, c.refunds AS cash_refunds
		, c.expenses AS expense_total
		, t.opening_cash + c.sales - c.refunds - c.expenses AS expected_cash
		, t.actual_cash
		, t.closing_denominations
		, t.actual_cash - (t.opening_cash + c.sales - c.refunds - c.expenses) AS difference
		, t.difference_reason`
	shiftFrom = `
	FROM shifts t
	LEFT JOIN cash_drawers d ON d.id = t.cash_drawer_id
	JOIN users u ON u.id = t.created_by
	CROSS JOIN LATERAL (
		SELECT COALESCE((SELECT SUM(s.grand_total) FROM sales s WHERE s.shift_id = t.id AND s.deleted_at IS NULL AND s.payment_method = 'cash'), 0) AS sales
			, COALESCE((SELECT SUM(r.refund_amount) FROM returns r WHERE r.shift_id = t.id AND r.deleted_at IS NULL AND r.refund_method = 'cash'), 0) AS refunds
			, COALESCE((SELECT SUM(f.amount) FROM finance_entries f WHERE f.shift_id = t.id AND f.deleted_at IS NULL), 0) AS expenses
	) c `
)

// LockShiftForRecord keeps a shift open while a sale or a refund is added to it: ErrShiftNotFound without one in the
// branch, ErrShiftClosed when it is already closed.
func LockShiftForRecord(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) error {
	return lockShift(ctx, tx, "Repositories-LockShiftForRecord", "KEY SHARE", branchID, shiftID)
}

func lockShift(ctx context.Context, tx pgx.Tx, ctxt, strength string, branchID, shiftID uuid.UUID) error {
	open, err := queryValue[bool](ctx, tx, ctxt, "SELECT t.closed_at IS NULL FROM shifts t WHERE t.id = $1 AND t.branch_id = $2 AND t.deleted_at IS NULL FOR "+strength, shiftID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrShiftNotFound
	}
	if err == nil && !open {
		return models.ErrShiftClosed
	}
	return err
}

func (q *shiftRepository) FindShifts(ctx context.Context, request *models.ShiftFilter) ([]*models.Shift, int64, error) {
	ctxt := "ShiftRepository-FindShifts"
	var cond conditions
	cond.add("t.branch_id = $%d", request.BranchID)
	cond.raw("t.deleted_at IS NULL")
	cond.add("t.opened_at::date >= $%d::date", request.StartDate)
	cond.add("t.opened_at::date <= $%d::date", request.EndDate)
	if request.CashDrawerID != nil {
		cond.add("t.cash_drawer_id = $%d", *request.CashDrawerID)
	}
	if request.CashierID != nil {
		cond.add("t.created_by = $%d", *request.CashierID)
	}
	where := cond.where()
	total, err := queryValue[int64](ctx, q.dbRead, ctxt, "SELECT COUNT(1) FROM shifts t "+where, cond.params...)
	if err != nil || total == 0 {
		return []*models.Shift{}, 0, err
	}
	response, err := queryRows[models.Shift](ctx, q.dbRead, ctxt, "SELECT "+shiftColumns+shiftFrom+where+" ORDER BY t.opened_at DESC"+paginate(request.Limit, request.Page), cond.params...)
	return response, total, err
}

func (q *shiftRepository) FindShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) (*models.Shift, error) {
	ctxt := "ShiftRepository-FindShift"
	response, err := queryRow[models.Shift](ctx, q.reader(tx), ctxt, "SELECT "+shiftColumns+`
		, COALESCE((
			SELECT JSON_AGG(JSON_BUILD_OBJECT(
				'id', f.id
				, 'spent_at', f.spent_at
				, 'amount', f.amount
				, 'description', COALESCE(f.description, '')
			) ORDER BY f.spent_at, f.id)
			FROM finance_entries f
			WHERE f.shift_id = t.id
				AND f.deleted_at IS NULL
		), '[]') AS expenses
		, COALESCE((
			SELECT JSON_AGG(x)
			FROM (
				SELECT s.payment_method
					, COUNT(1) AS transaction_count
					, SUM(s.grand_total) AS amount
				FROM sales s
				WHERE s.shift_id = t.id
					AND s.deleted_at IS NULL
				GROUP BY 1
				ORDER BY 1
			) x
		), '[]') AS payments`+shiftFrom+`
	WHERE t.id = $1
		AND t.branch_id = $2
		AND t.deleted_at IS NULL`, shiftID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrShiftNotFound
	}
	return response, err
}

func (q *shiftRepository) LockCashDrawer(ctx context.Context, tx pgx.Tx, branchID, cashDrawerID uuid.UUID) (bool, error) {
	ctxt := "ShiftRepository-LockCashDrawer"
	_, err := queryValue[uuid.UUID](ctx, tx, ctxt, "SELECT t.id FROM cash_drawers t WHERE t.id = $1 AND t.branch_id = $2 AND t.deleted_at IS NULL FOR NO KEY UPDATE", cashDrawerID, branchID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (q *shiftRepository) HasOpenShift(ctx context.Context, tx pgx.Tx, cashDrawerID uuid.UUID) (bool, error) {
	ctxt := "ShiftRepository-HasOpenShift"
	return queryValue[bool](ctx, tx, ctxt, "SELECT EXISTS(SELECT 1 FROM shifts t WHERE t.cash_drawer_id = $1 AND t.closed_at IS NULL AND t.deleted_at IS NULL)", cashDrawerID)
}

func (q *shiftRepository) CreateShift(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, request *models.ShiftOpenRequest, at time.Time) (uuid.UUID, error) {
	ctxt := "ShiftRepository-CreateShift"
	response, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO shifts (
		branch_id
		, cash_drawer_id
		, opening_cash
		, opening_denominations
		, opened_at
		, created_by
		, created_at
		, updated_by
		, updated_at
	) VALUES ($1, $2, $3, $4, $5, $6, $5, $6, $5)
	RETURNING id`, branchID, request.CashDrawerID, request.OpeningCash, request.OpeningDenominations, at, by(ctx))
	if err != nil {
		return response, err
	}
	return response, auditNew(ctx, tx, ctxt, "shifts", at, response)
}

func (q *shiftRepository) LockOpenShift(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID) error {
	return lockShift(ctx, tx, "ShiftRepository-LockOpenShift", "UPDATE", branchID, shiftID)
}

func (q *shiftRepository) CreateExpense(ctx context.Context, tx pgx.Tx, branchID, shiftID uuid.UUID, entryDate string, request *models.ShiftExpenseRequest, at time.Time) error {
	ctxt := "ShiftRepository-CreateExpense"
	id, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO finance_entries (
		branch_id
		, shift_id
		, cash_drawer_id
		, entry_date
		, spent_at
		, type
		, category
		, amount
		, payment_method
		, description
		, created_by
		, created_at
		, updated_by
		, updated_at
	)
	SELECT $1
		, t.id
		, t.cash_drawer_id
		, $3::date
		, $7
		, 'expense'
		, $4
		, $5
		, 'cash'
		, $6
		, $8
		, $7
		, $8
		, $7
	FROM shifts t
	WHERE t.id = $2
	RETURNING id`, branchID, shiftID, entryDate, models.ShiftExpenseCategory, request.Amount, request.Description, at, by(ctx))
	if err != nil {
		return err
	}
	return auditNew(ctx, tx, ctxt, "finance_entries", at, id)
}

func (q *shiftRepository) DeleteExpense(ctx context.Context, tx pgx.Tx, shiftID, expenseID uuid.UUID, deletion *models.Deletion) (bool, error) {
	ctxt := "ShiftRepository-DeleteExpense"
	deleted, err := deleteRows(ctx, tx, ctxt, "finance_entries", "WHERE t.id = $1 AND t.shift_id = $2 AND t.deleted_at IS NULL", []any{expenseID, shiftID}, deletion)
	return deleted > 0, err
}

func (q *shiftRepository) CloseShift(ctx context.Context, tx pgx.Tx, shiftID uuid.UUID, request *models.ShiftCloseRequest, at time.Time) error {
	return closeShift(ctx, tx, "ShiftRepository-CloseShift", shiftID, at, at, request.ActualCash, request.ClosingDenominations, request.DifferenceReason)
}

// closeShift writes how a shift ended. savedAt is later than closedAt for a shift closed offline.
func closeShift(ctx context.Context, tx pgx.Tx, ctxt string, shiftID uuid.UUID, closedAt, savedAt time.Time, actualCash float64, denominations []*models.Denomination, reason string) error {
	return audit(ctx, tx, ctxt, auditUpdated, "shifts", "", savedAt, func() error {
		_, err := execute(ctx, tx, ctxt, `UPDATE shifts SET
			closed_at = $2
			, actual_cash = $3
			, closing_denominations = $4
			, difference_reason = NULLIF($5, '')
			, updated_at = $6
			, updated_by = $7
		WHERE id = $1`, shiftID, closedAt, actualCash, denominations, reason, savedAt, by(ctx))
		return err
	}, shiftID)
}
