package models

import (
	"errors"
	"time"
	"uuid"
)

// RefundMethodCash is how a refund is paid unless the request says otherwise.
const RefundMethodCash = "cash"

var (
	ErrReturnNotFound = errors.New("return not found")

	// MapReturnSortings lists the fields a client may sort returns by (?sort=).
	MapReturnSortings = map[string]struct{}{
		"returned_at": {}, "created_at": {}, "return_number": {}, "refund_method": {}, "refund_amount": {}, "cashier_name": {}, "item_count": {},
	}
)

// Return is goods returned by a customer; items are filled when a single return is read.
type Return struct {
	ID uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4da0"`
	// when the goods came back; created_at is later for a return made offline
	ReturnedAt    time.Time     `json:"returned_at" example:"2026-11-08T10:32:00+07:00"`
	CreatedAt     time.Time     `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	ReturnNumber  string        `json:"return_number" example:"RJ/20261108/0001"`
	RefundMethod  *string       `json:"refund_method" example:"cash"`
	RefundAmount  float64       `json:"refund_amount" example:"36000"`
	Reason        *string       `json:"reason" example:"wrong size"`
	CashierName   string        `json:"cashier_name" example:"Abigael Lestari"`
	ItemCount     int64         `json:"item_count" example:"1"`
	SaleID        *uuid.UUID    `json:"sale_id,omitempty" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	ReceiptNumber *string       `json:"receipt_number,omitempty" example:"S/20261108/0007"`
	Items         []*ReturnItem `json:"items,omitempty"`
}

// ReturnItem is one line of a return; unit_cost repeats unit_price.
type ReturnItem struct {
	ProductID   *uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	ProductName string     `json:"product_name" example:"Kopi Susu Gula Aren"`
	Quantity    float64    `json:"quantity" example:"2"`
	UnitPrice   float64    `json:"unit_price" example:"18000"`
	UnitCost    float64    `json:"unit_cost" example:"18000"`
	Subtotal    float64    `json:"subtotal" example:"36000"`
}

// ReturnItemRequest is one line of the body of a return.
type ReturnItemRequest struct {
	ProductID uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	Quantity  float64   `json:"quantity" example:"2"`
}

// ReturnRequest is the body of POST /sales/{id}/returns.
type ReturnRequest struct {
	// how the money went back, cash by default
	RefundMethod string `json:"refund_method" example:"cash"`
	Reason       string `json:"reason" example:"wrong size"`
	// the open shift whose drawer paid the refund
	ShiftID *uuid.UUID           `json:"shift_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	Items   []*ReturnItemRequest `json:"items"`
}

// ReturnCreate is a validated return with who records it and when.
type ReturnCreate struct {
	*ReturnRequest
	// ID is the id a phone gave the return; the database makes one when nil.
	ID       *uuid.UUID
	BranchID uuid.UUID
	SaleID   uuid.UUID
	At       time.Time
	// ReceivedAt is when the server learned of it (At when empty).
	ReceivedAt time.Time
}

// SavedAt is when the server stores the return.
func (q *ReturnCreate) SavedAt() time.Time {
	if q.ReceivedAt.IsZero() {
		return q.At
	}
	return q.ReceivedAt
}

// ReturnFilter selects returns.
type ReturnFilter struct {
	BranchID uuid.UUID
	ReturnID uuid.UUID
	Keyword  string
	StartDate,
	EndDate string
	Sortings []Sorting
	Limit,
	Page int64
}
