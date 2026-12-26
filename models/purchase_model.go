package models

import (
	"errors"
	"time"
	"uuid"
)

const (
	ReturnKindSale     = "sale"
	ReturnKindPurchase = "purchase"

	RefundMethodCash = "cash"
)

var (
	ErrPurchaseNotFound = errors.New("purchase not found")
	ErrReturnNotFound   = errors.New("return not found")

	// MapPurchaseSortings lists the fields a client may sort purchases by (?sort=).
	MapPurchaseSortings = map[string]struct{}{
		"purchase_date": {}, "receipt_number": {}, "invoice_number": {},
		"subtotal": {}, "grand_total": {}, "staff_name": {}, "created_at": {},
	}
	// MapReturnSortings lists the fields a client may sort returns by (?sort=).
	MapReturnSortings = map[string]struct{}{
		"created_at": {}, "return_number": {}, "refund_method": {}, "refund_amount": {}, "cashier_name": {}, "item_count": {},
	}
)

// Purchase is goods bought for the shop; items are filled when a single purchase is read.
type Purchase struct {
	ID            uuid.UUID       `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d80"`
	CreatedAt     time.Time       `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	UpdatedAt     time.Time       `json:"updated_at" example:"2026-11-08T10:32:00+07:00"`
	ReceiptNumber string          `json:"receipt_number" example:"PO/20261108/0003"`
	PurchaseDate  string          `json:"purchase_date" example:"2026-11-08"`
	InvoiceNumber *string         `json:"invoice_number" example:"INV-88213"`
	PaymentMethod *string         `json:"payment_method" example:"bank_transfer" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	Subtotal      float64         `json:"subtotal" example:"1900000"`
	DiscountTotal float64         `json:"discount_total" example:"0"`
	TaxTotal      float64         `json:"tax_total" example:"0"`
	FeeTotal      float64         `json:"fee_total" example:"25000"`
	GrandTotal    float64         `json:"grand_total" example:"1925000"`
	StaffName     string          `json:"staff_name" example:"Abigael Lestari"`
	Note          *string         `json:"note" example:"monthly restock"`
	Items         []*PurchaseItem `json:"items,omitempty"`
}

// PurchaseItem is one line of a purchase.
type PurchaseItem struct {
	ProductID      *uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	ProductName    string     `json:"product_name" example:"Gula Aren 1 kg"`
	Quantity       float64    `json:"quantity" example:"20"`
	Unit           *string    `json:"unit" example:"kg"`
	UnitCost       float64    `json:"unit_cost" example:"95000"`
	DiscountAmount float64    `json:"discount_amount" example:"0"`
	Subtotal       float64    `json:"subtotal" example:"1900000"`
}

// PurchaseItemRequest is one line of the body of a purchase.
type PurchaseItemRequest struct {
	ProductID      uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	Quantity       float64   `json:"quantity" example:"20" minimum:"0"`
	Unit           string    `json:"unit" example:"kg"`
	UnitCost       float64   `json:"unit_cost" example:"95000" minimum:"0"`
	DiscountAmount float64   `json:"discount_amount" example:"0" minimum:"0"`
}

// PurchaseRequest is the body of POST /purchases and PUT /purchases/{id}. On an update only the attributes sent
// change; sending items replaces every line (stock is taken back and received again).
type PurchaseRequest struct {
	PurchaseDate  *string                `json:"purchase_date" example:"2026-11-08"`
	InvoiceNumber *string                `json:"invoice_number" example:"INV-88213"`
	PaymentMethod *string                `json:"payment_method" example:"bank_transfer" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	DiscountTotal *float64               `json:"discount_total" example:"0" minimum:"0"`
	TaxTotal      *float64               `json:"tax_total" example:"0" minimum:"0"`
	FeeTotal      *float64               `json:"fee_total" example:"25000" minimum:"0"`
	Note          *string                `json:"note" example:"monthly restock"`
	Items         []*PurchaseItemRequest `json:"items"`
}

// PurchaseWrite is a validated purchase with who records it and when. HasItems tells whether the body carried
// items; Nulls the attributes sent as null.
type PurchaseWrite struct {
	PurchaseRequest
	Nulls
	ID       uuid.UUID
	BranchID uuid.UUID
	Actor    Actor
	HasItems bool
	At       time.Time
}

// PurchaseFilter selects purchases.
type PurchaseFilter struct {
	BranchID   uuid.UUID
	PurchaseID uuid.UUID
	Keyword    string
	StartDate,
	EndDate string
	Sortings []Sorting
	Limit,
	Page int64
}

// PurchaseTotals is what the totals of a purchase are worked out from.
type PurchaseTotals struct {
	DiscountTotal float64
	TaxTotal      float64
	FeeTotal      float64
	Subtotal      float64
}

// Return is goods returned by a customer (kind sale) or sent back to where they were bought (kind purchase); items are filled when a
// single return is read.
type Return struct {
	ID             uuid.UUID     `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4da0"`
	CreatedAt      time.Time     `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	ReturnNumber   string        `json:"return_number" example:"RJ/20261108/0001"`
	RefundMethod   *string       `json:"refund_method" example:"cash"`
	RefundAmount   float64       `json:"refund_amount" example:"36000"`
	Reason         *string       `json:"reason" example:"wrong size"`
	CashierName    string        `json:"cashier_name" example:"Abigael Lestari"`
	ItemCount      int64         `json:"item_count" example:"1"`
	SaleID         *uuid.UUID    `json:"sale_id,omitempty" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	ReceiptNumber  *string       `json:"receipt_number,omitempty" example:"S/20261108/0007"`
	PurchaseID     *uuid.UUID    `json:"purchase_id,omitempty" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d80"`
	PurchaseNumber *string       `json:"purchase_number,omitempty" example:"PO/20261108/0003"`
	Items          []*ReturnItem `json:"items,omitempty"`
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

// ReturnRequest is the body of POST /sales/{id}/returns and POST /purchases/{id}/returns.
type ReturnRequest struct {
	// how the money went back, cash by default
	RefundMethod string `json:"refund_method" example:"cash"`
	Reason       string `json:"reason" example:"wrong size"`
	// the open shift whose drawer paid the refund; only for a sale
	ShiftID *uuid.UUID           `json:"shift_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	Items   []*ReturnItemRequest `json:"items"`
}

// ReturnCreate is a validated return with who records it and when.
type ReturnCreate struct {
	*ReturnRequest
	// ID is the id a phone gave the return; the database makes one when nil.
	ID         *uuid.UUID
	BranchID   uuid.UUID
	DocumentID uuid.UUID
	Kind       string
	Actor      Actor
	At         time.Time
	// ReceivedAt is when the server learned of it (At when empty).
	ReceivedAt time.Time
}

// ReturnFilter selects returns of a kind.
type ReturnFilter struct {
	BranchID uuid.UUID
	ReturnID uuid.UUID
	Kind     string
	Keyword  string
	StartDate,
	EndDate string
	Sortings []Sorting
	Limit,
	Page int64
}
