package models

import (
	"errors"
	"time"
	"uuid"
)

// ShiftExpenseCategory is the category of the expenses of a shift among the finance entries.
const ShiftExpenseCategory = "Shift expense"

var (
	ErrShiftNotFound = errors.New("shift not found")
	// ErrShiftClosed is returned when a closed shift would change.
	ErrShiftClosed = errors.New("shift is closed")
	// ErrShiftExpenseNotFound is returned when an expense is not one of the shift.
	ErrShiftExpenseNotFound = errors.New("shift expense not found")

	// Denominations lists the rupiah notes and coins a cashier counts, largest first.
	Denominations = []int64{100000, 50000, 20000, 10000, 5000, 2000, 1000, 500, 200, 100}
)

// Denomination is how many of a note or coin are in the drawer.
type Denomination struct {
	Value    int64 `json:"value" example:"100000" enums:"100000,50000,20000,10000,5000,2000,1000,500,200,100"`
	Quantity int64 `json:"quantity" example:"2"`
}

// Shift is a cashier shift on a cash drawer. expected_cash is the opening cash plus the cash sales, minus the cash
// refunds and the expenses; difference is the counted cash (actual_cash) minus the expected cash.
type Shift struct {
	ID                   uuid.UUID       `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	OpenedAt             time.Time       `json:"opened_at" example:"2026-11-08T08:00:00+07:00"`
	ClosedAt             *time.Time      `json:"closed_at" example:"2026-11-08T16:00:00+07:00"`
	CashDrawerID         *uuid.UUID      `json:"cash_drawer_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d72"`
	CashierID            *uuid.UUID      `json:"cashier_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	CashDrawerName       *string         `json:"cash_drawer_name" example:"Front counter"`
	CashierName          *string         `json:"cashier_name" example:"Abigael Lestari"`
	OpeningCash          float64         `json:"opening_cash" example:"200000"`
	OpeningDenominations []*Denomination `json:"opening_denominations"`
	CashSales            float64         `json:"cash_sales" example:"1250000"`
	CashRefunds          float64         `json:"cash_refunds" example:"35000"`
	ExpenseTotal         float64         `json:"expense_total" example:"15000"`
	ExpectedCash         float64         `json:"expected_cash" example:"1400000"`
	ActualCash           *float64        `json:"actual_cash" example:"1398000"`
	ClosingDenominations []*Denomination `json:"closing_denominations"`
	Difference           *float64        `json:"difference" example:"-2000"`
	DifferenceReason     *string         `json:"difference_reason" example:"Wrong change"`
	Expenses             []*ShiftExpense `json:"expenses,omitempty"`
	Payments             []*ShiftPayment `json:"payments,omitempty"`
}

// ExpenseRemovedOffline is the reason of an expense that a cashier took back before the phone sent it again.
const ExpenseRemovedOffline = "Removed from the shift on the phone"

// ShiftExpense is something paid with cash from the drawer during a shift. It is stored as a finance entry, so it
// also counts in the cash flow and in profit and loss.
type ShiftExpense struct {
	ID          uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d73"`
	SpentAt     time.Time `json:"spent_at" example:"2026-11-08T12:10:00+07:00"`
	Amount      float64   `json:"amount" example:"15000"`
	Description string    `json:"description" example:"Ice"`
}

// ShiftPayment totals the sales of a shift per payment method.
type ShiftPayment struct {
	PaymentMethod    string  `json:"payment_method" example:"cash"`
	TransactionCount int64   `json:"transaction_count" example:"42"`
	Amount           float64 `json:"amount" example:"1250000"`
}

// ShiftOpenRequest is the body of POST /shifts. The notes and coins must add up to the opening cash.
type ShiftOpenRequest struct {
	CashDrawerID         uuid.UUID       `json:"cash_drawer_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d72"`
	OpeningCash          float64         `json:"opening_cash" example:"200000"`
	OpeningDenominations []*Denomination `json:"opening_denominations"`
}

// ShiftExpenseRequest is the body of POST /shifts/{id}/expenses; both are required.
type ShiftExpenseRequest struct {
	Amount      float64 `json:"amount" example:"15000"`
	Description string  `json:"description" example:"Ice"`
}

// ShiftCloseRequest is the body of POST /shifts/{id}/close. The notes and coins must add up to the counted cash; when
// that is not the expected cash, the reason is required.
type ShiftCloseRequest struct {
	ActualCash           float64         `json:"actual_cash" example:"1398000"`
	ClosingDenominations []*Denomination `json:"closing_denominations"`
	DifferenceReason     string          `json:"difference_reason" example:"Wrong change"`
}

// ShiftFilter selects shifts.
type ShiftFilter struct {
	BranchID     uuid.UUID
	CashDrawerID *uuid.UUID
	CashierID    *uuid.UUID
	StartDate,
	EndDate string
	Limit,
	Page int64
}
