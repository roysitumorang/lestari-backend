package models

import (
	"errors"
	"time"
	"uuid"
)

// Keys of the branch settings.
const (
	SettingPoints        = "points"
	SettingStore         = "store"
	SettingDefaultTax    = "default-tax"
	SettingServiceCharge = "service-charge"
	SettingRounding      = "rounding"
	SettingReceipt       = "receipt"
	SettingDisplay       = "display"
)

var (
	ErrSettingUnknown = errors.New("unknown setting")
)

// NewSetting returns the setting of a key with its default values, or nil for an unknown key.
func NewSetting(key string) any {
	switch key {
	case SettingPoints:
		return &PointsSetting{EarnSpendAmount: 10000, EarnPoints: 1, RedeemPointValue: 100}
	case SettingStore:
		return &StoreSetting{CountryCode: "ID", Currency: "IDR", Timezone: "Asia/Jakarta", StockValuationMethod: "average"}
	case SettingDefaultTax:
		return &DefaultTaxSetting{}
	case SettingServiceCharge:
		return &ServiceChargeSetting{Name: "Service charge", ApplyBeforeTax: true}
	case SettingRounding:
		return &RoundingSetting{Mode: "nearest", Multiple: 100}
	case SettingReceipt:
		return &ReceiptSetting{ShowLogo: true, ShowReceiptNumber: true, ShowTotalQuantity: true, FooterNote: new("Thank you for shopping with us!")}
	case SettingDisplay:
		return &DisplaySetting{ColorTheme: "emerald", ShowBreadcrumbs: true, Language: "en"}
	}
	return nil
}

// PointsSetting configures loyalty points.
type PointsSetting struct {
	IsEnabled         bool `json:"is_enabled" example:"true"`
	EarnOnCreditSales bool `json:"earn_on_credit_sales" example:"false"`
	// earn_points points for every earn_spend_amount spent
	EarnSpendAmount float64 `json:"earn_spend_amount" example:"10000" minimum:"0"`
	EarnPoints      float64 `json:"earn_points" example:"1" minimum:"0"`
	// what one redeemed point is worth
	RedeemPointValue    float64 `json:"redeem_point_value" example:"100" minimum:"0"`
	MinimumRedeemPoints float64 `json:"minimum_redeem_points" example:"0" minimum:"0"`
	ExpiryDays          float64 `json:"expiry_days" example:"0" minimum:"0"`
}

// StoreSetting is the profile of the branch as documents show it.
type StoreSetting struct {
	LogoURL              *string    `json:"logo_url" example:"/uploads/logo.png"`
	CoverURL             *string    `json:"cover_url" example:"/uploads/cover.jpg"`
	Name                 string     `json:"name" example:"Apotik Lestari"`
	OwnerName            *string    `json:"owner_name" example:"Abigael Lestari"`
	Phone                *string    `json:"phone" example:"+6281234567890"`
	Motto                *string    `json:"motto" example:"Sehat bersama Lestari"`
	BusinessType         *string    `json:"business_type" example:"Pharmacy & beauty"`
	BusinessTypeOther    *string    `json:"business_type_other" example:""`
	Address              *string    `json:"address" example:"Jl. Sisingamangaraja No. 12, Balige"`
	CountryCode          string     `json:"country_code" example:"ID" enums:"ID,MY,SG,TL"`
	ProvinceID           *uuid.UUID `json:"province_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	CityID               *uuid.UUID `json:"city_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	PostalCode           *string    `json:"postal_code" example:"22312"`
	Latitude             *float64   `json:"latitude" example:"2.3333" minimum:"-90" maximum:"90"`
	Longitude            *float64   `json:"longitude" example:"99.0667" minimum:"-180" maximum:"180"`
	StockValuationMethod string     `json:"stock_valuation_method" example:"average" enums:"default,fifo,lifo,average"`
	Currency             string     `json:"currency" example:"IDR" enums:"IDR,MYR,SGD,USD,AUD,EUR"`
	Timezone             string     `json:"timezone" example:"Asia/Jakarta" enums:"Asia/Jakarta,Asia/Makassar,Asia/Jayapura"`
	// true: a sale may take stock below zero
	AllowNegativeStock bool `json:"allow_negative_stock" example:"false"`
}

// DefaultTaxSetting is the tax a sale gets when it names none.
type DefaultTaxSetting struct {
	IsEnabled   bool    `json:"is_enabled" example:"true"`
	IsInclusive bool    `json:"is_inclusive" example:"false"`
	Rate        float64 `json:"rate" example:"11" minimum:"0" maximum:"100"`
}

// ServiceChargeSetting adds a percentage to every sale.
type ServiceChargeSetting struct {
	IsEnabled      bool    `json:"is_enabled" example:"true"`
	ApplyBeforeTax bool    `json:"apply_before_tax" example:"true"`
	Name           string  `json:"name" example:"Service charge"`
	Rate           float64 `json:"rate" example:"5" minimum:"0" maximum:"100"`
}

// RoundingSetting rounds the total of a sale.
type RoundingSetting struct {
	IsEnabled bool    `json:"is_enabled" example:"true"`
	Mode      string  `json:"mode" example:"nearest" enums:"nearest,up,down"`
	Multiple  float64 `json:"multiple" example:"100" enums:"50,100,500,1000"`
}

// ReceiptSetting chooses what a receipt shows.
type ReceiptSetting struct {
	ShowLogo            bool    `json:"show_logo" example:"true"`
	AutoPrint           bool    `json:"auto_print" example:"false"`
	ShowReceiptNumber   bool    `json:"show_receipt_number" example:"true"`
	ShowReceiptCode     bool    `json:"show_receipt_code" example:"false"`
	ShowSequenceNumber  bool    `json:"show_sequence_number" example:"false"`
	ShowUnit            bool    `json:"show_unit" example:"false"`
	ShowCustomerAddress bool    `json:"show_customer_address" example:"false"`
	ShowTotalQuantity   bool    `json:"show_total_quantity" example:"true"`
	ShowSignature       bool    `json:"show_signature" example:"false"`
	ShowPriceType       bool    `json:"show_price_type" example:"false"`
	SeparateAdminFee    bool    `json:"separate_admin_fee" example:"false"`
	ShowPoints          bool    `json:"show_points" example:"false"`
	HideTaxPercentage   bool    `json:"hide_tax_percentage" example:"false"`
	ShowQRCode          bool    `json:"show_qr_code" example:"false"`
	LogoURL             *string `json:"logo_url" example:"/uploads/receipt-logo.png"`
	HeaderNote          *string `json:"header_note" example:"NPWP 01.234.567.8-901.000"`
	FooterNote          *string `json:"footer_note" example:"Thank you for shopping with us!"`
}

// ReceiptFlags are the true/false attributes of ReceiptSetting.
var ReceiptFlags = []string{"show_logo", "auto_print", "show_receipt_number", "show_receipt_code", "show_sequence_number", "show_unit",
	"show_customer_address", "show_total_quantity", "show_signature", "show_price_type", "separate_admin_fee", "show_points",
	"hide_tax_percentage", "show_qr_code"}

// DisplaySetting is how the back office looks, and the language used when a request names none.
type DisplaySetting struct {
	ColorTheme      string `json:"color_theme" example:"emerald" enums:"emerald,ivory,charcoal"`
	ShowBreadcrumbs bool   `json:"show_breadcrumbs" example:"true"`
	Language        string `json:"language" example:"en" enums:"en,id"`
}

// SettingUpdate changes the attributes in Patch of one setting of a branch; a nil value clears an attribute.
type SettingUpdate struct {
	StoreID,
	BranchID,
	HeadOfficeID uuid.UUID
	Key   string
	Patch map[string]any
	At    time.Time
}

// Storage is how much space the data of a store takes.
type Storage struct {
	UsedMB           float64 `json:"used_mb" example:"12.4"`
	TransactionCount int64   `json:"transaction_count" example:"1840"`
}

// ResetOTPRequest is the body of POST /settings/reset-data/otp.
type ResetOTPRequest struct {
	Channel string `json:"channel" example:"email" enums:"email,whatsapp"`
}

// ResetDataRequest is the body of POST /settings/reset-data.
type ResetDataRequest struct {
	DataTypes []string `json:"data_types" example:"sales,shifts"`
	// all, or only one year or month of the dated data
	Scope string `json:"scope" example:"month" enums:"all,year,month"`
	Year  int    `json:"year" example:"2026"`
	Month int    `json:"month" example:"10"`
	OTP   string `json:"otp" example:"123456"`
}

// ResetDataTypes are the kinds of data a reset can delete.
var ResetDataTypes = []string{"images", "products", "sales", "purchases", "customers", "suppliers", "staff", "taxes", "discounts", "categories",
	"fees", "promotions", "shifts", "points", "held_transactions"}

// DataReset is a validated reset of one branch. StartDate and EndDate (YYYY-MM-DD) bound the dated data.
type DataReset struct {
	StoreID,
	BranchID uuid.UUID
	DataTypes []string
	StartDate,
	EndDate string
	At time.Time
}

// Upload is a stored file.
type Upload struct {
	ID       uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	StoreID  uuid.UUID `json:"-"`
	Path     string    `json:"-"`
	URL      string    `json:"url" example:"https://backoffice.example.com/uploads/019a…/3f9c1d.jpg"`
	MimeType string    `json:"mime_type" example:"image/jpeg"`
	Size     int64     `json:"size" example:"48213"`
	Purpose  string    `json:"-"`
}

// Region is a province or a city.
type Region struct {
	ID         uuid.UUID  `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Name       string     `json:"name" example:"SUMATERA UTARA"`
	ProvinceID *uuid.UUID `json:"province_id,omitempty" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
}
