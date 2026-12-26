package models

import (
	"time"
	"uuid"

	"github.com/goccy/go-json"
)

// Kinds and outcomes of the records a phone sends.
const (
	SyncKindShift        = "shift"
	SyncKindFinanceEntry = "finance_entry"
	SyncKindSale         = "sale"
	SyncKindReturn       = "return"

	// SyncStatusCreated: the record was stored (or, for a shift, closed) now.
	SyncStatusCreated = "created"
	// SyncStatusDuplicate: the record was stored by an earlier request; the phone can drop it.
	SyncStatusDuplicate = "duplicate"
	// SyncStatusFailed: the record was refused; message says why. The phone keeps it.
	SyncStatusFailed = "failed"

	// SyncPushLimit is how many records one request may carry.
	SyncPushLimit = 500
)

// SyncOverlap is added to the time of the last download, so a change that was being saved during that download is
// not missed. A product may therefore arrive twice.
const SyncOverlap = 5 * time.Minute

// SyncProduct is a product as the cashier app stores it.
type SyncProduct struct {
	ID            uuid.UUID  `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Name          string     `json:"name" example:"Kopi Susu Gula Aren"`
	ItemType      string     `json:"item_type" example:"product" enums:"product,service"`
	SKU           string     `json:"sku" example:"P000001"`
	Barcode       *string    `json:"barcode" example:"8991234567890"`
	CategoryID    *uuid.UUID `json:"category_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	Unit          *string    `json:"unit" example:"cup"`
	SellingPrice  float64    `json:"selling_price" example:"18000"`
	PriceType     string     `json:"price_type" example:"single" enums:"single,wholesale"`
	TaxID         *uuid.UUID `json:"tax_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6c"`
	DiscountType  *string    `json:"discount_type" example:"percent" enums:"percent,amount"`
	DiscountValue *float64   `json:"discount_value" example:"10"`
	// [{"min_quantity": 12, "price": 17000}]
	WholesalePrices json.RawMessage `json:"wholesale_prices" swaggertype:"array,object"`
	// names and selling prices only
	Variants     json.RawMessage `json:"variants" swaggertype:"array,object"`
	TrackStock   bool            `json:"track_stock" example:"true"`
	Stock        float64         `json:"stock" example:"24"`
	MinimumStock *float64        `json:"minimum_stock" example:"5"`
	ImageURL     *string         `json:"image_url" example:"/uploads/kopi-susu.jpg"`
	IsAvailable  bool            `json:"is_available" example:"true"`
	UpdatedAt    time.Time       `json:"updated_at" example:"2026-11-08T10:32:00+07:00"`
}

// SyncItem is an entry of a short list: a category, tax, discount, fee, payment method or cash drawer.
type (
	SyncCategory struct {
		ID        uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
		Name      string    `json:"name" example:"Beverages"`
		Color     *string   `json:"color" example:"#198754"`
		SortOrder *int64    `json:"sort_order" example:"1"`
	}
	SyncTax struct {
		ID          uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6c"`
		Name        string    `json:"name" example:"PPN"`
		Rate        float64   `json:"rate" example:"11"`
		IsInclusive bool      `json:"is_inclusive" example:"false"`
	}
	SyncDiscount struct {
		ID    uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6d"`
		Name  string    `json:"name" example:"Rp 2.000 off"`
		Type  string    `json:"type" example:"amount" enums:"percent,amount"`
		Value float64   `json:"value" example:"2000"`
	}
	SyncFee struct {
		ID         uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6e"`
		Name       string    `json:"name" example:"Packaging"`
		AmountType string    `json:"amount_type" example:"amount" enums:"percent,amount"`
		Amount     float64   `json:"amount" example:"1000"`
	}
	SyncPaymentMethod struct {
		ID   uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
		Name string    `json:"name" example:"QRIS"`
		Type string    `json:"type" example:"qris" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	}
	SyncCashDrawer struct {
		ID   uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d72"`
		Name string    `json:"name" example:"Main drawer"`
	}
)

// SyncSettings are the settings a sale and its receipt need.
type SyncSettings struct {
	Store         StoreSetting         `json:"store"`
	Receipt       ReceiptSetting       `json:"receipt"`
	DefaultTax    DefaultTaxSetting    `json:"default_tax"`
	ServiceCharge ServiceChargeSetting `json:"service_charge"`
	Rounding      RoundingSetting      `json:"rounding"`
}

// SyncDownload is the data of GET /sync: the products changed since the last download, and the short lists and
// settings whole (they replace what the phone has).
type SyncDownload struct {
	// send it as ?since= of the next download
	SyncedAt time.Time `json:"synced_at" example:"2026-11-08T10:32:00.123456+07:00"`
	// true: products holds every product, so the phone drops the ones it does not find there
	IsFull            bool                 `json:"is_full" example:"false"`
	Products          []*SyncProduct       `json:"products"`
	DeletedProductIDs []uuid.UUID          `json:"deleted_product_ids" swaggertype:"array,string" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d70"`
	Categories        []*SyncCategory      `json:"categories"`
	Taxes             []*SyncTax           `json:"taxes"`
	Discounts         []*SyncDiscount      `json:"discounts"`
	Fees              []*SyncFee           `json:"fees"`
	PaymentMethods    []*SyncPaymentMethod `json:"payment_methods"`
	CashDrawers       []*SyncCashDrawer    `json:"cash_drawers"`
	Settings          *SyncSettings        `json:"settings"`
}

// SyncShift is a cashier shift opened on a phone. It is sent when it opens and again, with the same id, when it
// closes; or once with both.
type SyncShift struct {
	ID           uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	CashDrawerID uuid.UUID `json:"cash_drawer_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d72"`
	OpenedAt     time.Time `json:"opened_at" example:"2026-11-08T08:00:00+07:00"`
	OpeningCash  float64   `json:"opening_cash" example:"200000"`
	// empty while the shift is open
	ClosedAt   *time.Time `json:"closed_at" example:"2026-11-08T16:00:00+07:00"`
	ActualCash float64    `json:"actual_cash" example:"1400000"`
	CashIn     float64    `json:"cash_in" example:"0"`
	CashOut    float64    `json:"cash_out" example:"50000"`
}

// SyncFinanceEntry is cash put in or taken out on a phone.
type SyncFinanceEntry struct {
	ID            uuid.UUID  `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d73"`
	CreatedAt     time.Time  `json:"created_at" example:"2026-11-08T12:10:00+07:00"`
	Type          string     `json:"type" example:"expense" enums:"income,expense"`
	Category      string     `json:"category" example:"Electricity"`
	Amount        float64    `json:"amount" example:"50000"`
	PaymentMethod string     `json:"payment_method" example:"cash" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	CashDrawerID  *uuid.UUID `json:"cash_drawer_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d72"`
	Description   string     `json:"description" example:"Token listrik"`
}

// SyncSaleItem is one line of a sale made on a phone, at the price the customer paid.
type SyncSaleItem struct {
	ProductID   uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	ProductName string    `json:"product_name" example:"Kopi Susu Gula Aren"`
	VariantName string    `json:"variant_name" example:""`
	Quantity    float64   `json:"quantity" example:"2"`
	UnitPrice   float64   `json:"unit_price" example:"18000"`
	// discount of the whole line
	DiscountAmount float64 `json:"discount_amount" example:"0"`
}

// SyncSale is a sale made on a phone. Its amounts are what the receipt shows and are stored as they are, even if
// prices or taxes changed on the server since; they must add up.
type SyncSale struct {
	ID uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d74"`
	// unique in the branch; give every phone its own prefix
	ReceiptNumber string          `json:"receipt_number" example:"S/20261108/A7K2-0001"`
	CreatedAt     time.Time       `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	ShiftID       *uuid.UUID      `json:"shift_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6f"`
	PaymentMethod string          `json:"payment_method" example:"cash" enums:"cash,debit,credit_card,qris,e_wallet,bank_transfer,other"`
	Items         []*SyncSaleItem `json:"items"`
	// discount on the whole sale
	DiscountTotal  float64    `json:"discount_total" example:"1000"`
	ServiceCharge  float64    `json:"service_charge" example:"0"`
	TaxID          *uuid.UUID `json:"tax_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6c"`
	TaxName        string     `json:"tax_name" example:"PPN"`
	TaxRate        float64    `json:"tax_rate" example:"0"`
	TaxIsInclusive bool       `json:"tax_is_inclusive" example:"false"`
	TaxTotal       float64    `json:"tax_total" example:"0"`
	Fees           []*SaleFee `json:"fees"`
	Rounding       float64    `json:"rounding" example:"0"`
	GrandTotal     float64    `json:"grand_total" example:"37000"`
	// what the customer handed over
	PaidAmount float64 `json:"paid_amount" example:"50000"`
	Label      string  `json:"label" example:""`
	Note       string  `json:"note" example:""`
}

// SyncReturn is goods a customer returned to a phone; the refund is worked out from what was paid for them.
type SyncReturn struct {
	ID           uuid.UUID            `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d75"`
	SaleID       uuid.UUID            `json:"sale_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d74"`
	CreatedAt    time.Time            `json:"created_at" example:"2026-11-08T11:05:00+07:00"`
	RefundMethod string               `json:"refund_method" example:"cash"`
	Reason       string               `json:"reason" example:"wrong size"`
	Items        []*ReturnItemRequest `json:"items"`
}

// SyncUpload is the body of POST /sync: what was recorded on a phone since the last upload.
type SyncUpload struct {
	Shifts         []*SyncShift        `json:"shifts"`
	FinanceEntries []*SyncFinanceEntry `json:"finance_entries"`
	Sales          []*SyncSale         `json:"sales"`
	Returns        []*SyncReturn       `json:"returns"`
}

// SyncResult is the outcome of one record.
type SyncResult struct {
	Kind    string    `json:"kind" example:"sale" enums:"shift,finance_entry,sale,return"`
	ID      uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d74"`
	Status  string    `json:"status" example:"created" enums:"created,duplicate,failed"`
	Message string    `json:"message,omitempty" example:""`
}

// SyncUploadResponse is the data of POST /sync: one result per record.
type SyncUploadResponse struct {
	Results []*SyncResult `json:"results"`
	Failed  int           `json:"failed" example:"0"`
}

// SyncContext is who sends records, to which branch and when the server received them.
type SyncContext struct {
	StoreID,
	BranchID uuid.UUID
	Actor Actor
	At    time.Time
}
