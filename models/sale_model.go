package models

import (
	"errors"
	"time"
	"uuid"
)

const (
	StockMovementTypeSale   = "sale"
	StockMovementTypeVoid   = "void"
	StockMovementTypeReturn = "return"
)

var (
	ErrSaleNotFound = errors.New("sale not found")
	// ErrSaleConflict is returned when the receipt number is already used in the branch.
	ErrSaleConflict = errors.New("sale already exists")
	// ErrSyncConflict is returned when the id of a record sent by a phone is used elsewhere.
	ErrSyncConflict = errors.New("record id already in use")

	// SalePaymentMethods are the ways a sale is paid.
	SalePaymentMethods = []string{"cash", "debit", "credit_card", "qris", "e_wallet", "bank_transfer", "other"}

	// MapSaleSortings lists the fields a client may sort sales by (?sort=).
	MapSaleSortings = map[string]struct{}{
		"sold_at": {}, "created_at": {}, "receipt_number": {}, "cashier_name": {}, "payment_method": {},
		"subtotal": {}, "discount_total": {}, "tax_total": {}, "grand_total": {}, "paid_amount": {}, "profit": {},
	}
)

// Sale is one sales transaction; items and fees are filled when a single sale is read.
type Sale struct {
	ID uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	// when the customer paid; created_at is later for a sale made offline
	SoldAt        time.Time  `json:"sold_at" example:"2026-11-08T10:32:00+07:00"`
	CreatedAt     time.Time  `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	UpdatedAt     time.Time  `json:"updated_at" example:"2026-11-08T10:32:00+07:00"`
	ReceiptNumber string     `json:"receipt_number" example:"S/20261108/0007"`
	CashierID     *uuid.UUID `json:"cashier_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	CashierName   string     `json:"cashier_name" example:"Abigael Lestari"`
	PaymentMethod string     `json:"payment_method" example:"cash" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	Subtotal      float64    `json:"subtotal" example:"150000"`
	DiscountTotal float64    `json:"discount_total" example:"5000"`
	TaxName       *string    `json:"tax_name" example:"PPN"`
	TaxTotal      float64    `json:"tax_total" example:"15950"`
	ServiceCharge float64    `json:"service_charge" example:"0"`
	FeeTotal      float64    `json:"fee_total" example:"2000"`
	Rounding      float64    `json:"rounding" example:"50"`
	GrandTotal    float64    `json:"grand_total" example:"163000"`
	PaidAmount    float64    `json:"paid_amount" example:"163000"`
	ChangeAmount  float64    `json:"change_amount" example:"37000"`
	// null for cashiers
	Profit *float64    `json:"profit" example:"42000"`
	Label  *string     `json:"label" example:"Table 4"`
	Note   *string     `json:"note" example:"no sugar"`
	Items  []*SaleItem `json:"items,omitempty"`
	Fees   []*SaleFee  `json:"fees,omitempty"`
}

// SaleItem is one line of a sale.
type SaleItem struct {
	ID             uuid.UUID  `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6d"`
	ProductID      *uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	ProductName    string     `json:"product_name" example:"Kopi Susu Gula Aren"`
	VariantName    *string    `json:"variant_name" example:"Large"`
	Quantity       float64    `json:"quantity" example:"2"`
	UnitPrice      float64    `json:"unit_price" example:"18000"`
	DiscountAmount float64    `json:"discount_amount" example:"0"`
	Subtotal       float64    `json:"subtotal" example:"36000"`
}

// SaleFee is one additional fee charged on a sale.
type SaleFee struct {
	FeeName string  `json:"fee_name" example:"Packaging"`
	Amount  float64 `json:"amount" example:"2000"`
}

// SaleItemRequest is one line of the body of POST /sales.
type SaleItemRequest struct {
	ProductID uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
	Quantity  float64   `json:"quantity" example:"2"`
	// overrides the price worked out from the product (its wholesale prices)
	UnitPrice *float64 `json:"unit_price" example:"18000"`
	// overrides the discount of the product
	DiscountAmount *float64 `json:"discount_amount" example:"0"`
}

// SaleRequest is the body of POST /sales, as sent by cashier apps.
type SaleRequest struct {
	// generated (S/YYYYMMDD/NNNN) when empty
	ReceiptNumber string `json:"receipt_number" example:""`
	// when the sale happened (ISO 8601); now when empty, for sales made offline
	SoldAt        string             `json:"sold_at" example:"2026-11-08T10:32:00+07:00"`
	ShiftID       *uuid.UUID         `json:"shift_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	PaymentMethod string             `json:"payment_method" example:"cash" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	Items         []*SaleItemRequest `json:"items"`
	// manual discount on the whole sale
	DiscountTotal float64 `json:"discount_total" example:"5000"`
	// the default tax of the branch applies when empty
	TaxID  *uuid.UUID  `json:"tax_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d70"`
	FeeIDs []uuid.UUID `json:"fee_ids" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d71"`
	// what the customer handed over; the grand total when empty
	PaidAmount *float64 `json:"paid_amount" example:"200000"`
	Label      string   `json:"label" example:"Table 4"`
	Note       string   `json:"note" example:"no sugar"`
}

// SaleCreate is a validated sale with who records it and when.
type SaleCreate struct {
	*SaleRequest
	BranchID uuid.UUID
	At       time.Time
	// ReceivedAt is when the server learned of a sale made earlier.
	ReceivedAt time.Time
}

// SaleFilter selects sales.
type SaleFilter struct {
	BranchID  uuid.UUID
	SaleID    uuid.UUID
	Keyword   string
	CashierID *uuid.UUID
	PaymentMethod,
	StartDate,
	EndDate string
	Sortings []Sorting
	Limit,
	Page int64
}

// SaleRecord is a sale as written by the service.
type SaleRecord struct {
	Sale
	BranchID uuid.UUID
	ShiftID,
	TaxID *uuid.UUID
	TaxRate,
	CostTotal,
	MDRRate,
	MDRAmount float64
}

// SaleItemRecord is a sale line as written by the service.
type SaleItemRecord struct {
	SaleItem
	SaleID     uuid.UUID
	CategoryID *uuid.UUID
	UnitCost   float64
}

// SaleProduct is a product as sold: its prices, recipe and stock, locked for the transaction.
type SaleProduct struct {
	ID              uuid.UUID
	Name            string
	CategoryID      *uuid.UUID
	SellingPrice    float64
	PurchasePrice   float64
	PriceType       string
	DiscountType    *string
	DiscountValue   *float64
	WholesalePrices []*WholesalePrice
	Ingredients     []*Ingredient
	VariantName     *string
	HasVariants     bool
	IsAvailable     bool
	TrackStock      bool
	Stock           float64
}

// DisplayName is the name, and the variant after it.
func (q *SaleProduct) DisplayName() string {
	if q.VariantName == nil {
		return q.Name
	}
	return q.Name + " / " + *q.VariantName
}

// WholesalePrice is the price from a minimum quantity on.
type WholesalePrice struct {
	MinQuantity float64 `json:"min_quantity"`
	Price       float64 `json:"price"`
}

// Ingredient is a product consumed when a recipe product is sold.
type Ingredient struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  float64   `json:"quantity"`
}

// SaleTax is the tax applied to a sale.
type SaleTax struct {
	Name        string
	Rate        float64
	IsInclusive bool
}

// SaleFeeRule is a fee as configured: a fixed amount or a percentage of the net sale.
type SaleFeeRule struct {
	Name       string
	AmountType string
	Amount     float64
}

// MDR is the merchant discount rate of a payment method.
type MDR struct {
	MDRType  *string
	MDRValue *float64
}

// SoldQuantity is how much of a product a document carries.
type SoldQuantity struct {
	ProductID   uuid.UUID
	ProductName string
	Quantity    float64
	UnitPrice   float64
}
