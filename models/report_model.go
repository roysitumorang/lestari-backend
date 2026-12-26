package models

import (
	"time"
	"uuid"
)

// Code generated from the report definitions; the shared types live in report_types.go.

// ProfitLossRow is a row of the profit & loss report.
type ProfitLossRow struct {
	Date            string  `json:"date" example:"2026-11-08"`
	GrossSales      float64 `json:"gross_sales" example:"150000"`
	Discounts       float64 `json:"discounts" example:"5000"`
	CostOfGoodsSold float64 `json:"cost_of_goods_sold" example:"90000"`
	GrossProfit     float64 `json:"gross_profit" example:"55000"`
	OtherIncome     float64 `json:"other_income" example:"0"`
	MDRFees         float64 `json:"mdr_fees" example:"1050"`
	OtherExpenses   float64 `json:"other_expenses" example:"20000"`
	NetProfit       float64 `json:"net_profit" example:"30950"`
}

// ProfitLossSummary sums the profit & loss report up.
type ProfitLossSummary struct {
	GrossSales      float64 `json:"gross_sales" example:"150000"`
	Discounts       float64 `json:"discounts" example:"5000"`
	CostOfGoodsSold float64 `json:"cost_of_goods_sold" example:"90000"`
	GrossProfit     float64 `json:"gross_profit" example:"55000"`
	OtherIncome     float64 `json:"other_income" example:"0"`
	MDRFees         float64 `json:"mdr_fees" example:"1050"`
	OtherExpenses   float64 `json:"other_expenses" example:"20000"`
	NetProfit       float64 `json:"net_profit" example:"30950"`
	PurchaseTotal   float64 `json:"purchase_total" example:"1925000"`
}

// CashFlowRow is a row of the cash flow report.
type CashFlowRow struct {
	Date        time.Time `json:"date" example:"2026-11-08"`
	Type        string    `json:"type" example:"income"`
	Source      string    `json:"source" example:"sale"`
	Category    *string   `json:"category" example:"cash"`
	Description *string   `json:"description" example:"Sale S/20261108/0007"`
	Amount      float64   `json:"amount" example:"150000"`
}

// CashFlowSummary sums the cash flow report up.
type CashFlowSummary struct {
	TotalIncome  float64 `json:"total_income" example:"4500000"`
	TotalExpense float64 `json:"total_expense" example:"1200000"`
	NetCashFlow  float64 `json:"net_cash_flow" example:"3300000"`
}

// DailySalesRow is a row of the daily sales report.
type DailySalesRow struct {
	Date             string  `json:"date" example:"2026-11-08"`
	TransactionCount int64   `json:"transaction_count" example:"12"`
	GrossSales       float64 `json:"gross_sales" example:"150000"`
	Discounts        float64 `json:"discounts" example:"5000"`
	Taxes            float64 `json:"taxes" example:"15950"`
	NetSales         float64 `json:"net_sales" example:"145000"`
	Profit           float64 `json:"profit" example:"42000"`
}

// DailySalesSummary sums the daily sales report up.
type DailySalesSummary struct {
	TransactionCount int64   `json:"transaction_count" example:"12"`
	GrossSales       float64 `json:"gross_sales" example:"150000"`
	Discounts        float64 `json:"discounts" example:"5000"`
	Taxes            float64 `json:"taxes" example:"15950"`
	NetSales         float64 `json:"net_sales" example:"145000"`
	Profit           float64 `json:"profit" example:"42000"`
}

// SalesTransactionsSummary sums the sales transactions report up.
type SalesTransactionsSummary struct {
	TransactionCount int64   `json:"transaction_count" example:"12"`
	GrandTotal       float64 `json:"grand_total" example:"150000"`
	Profit           float64 `json:"profit" example:"42000"`
}

// SalesByProductRow is a row of the sales by product report.
type SalesByProductRow struct {
	ProductID       *uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	ProductName     string     `json:"product_name" example:"Kopi Susu Gula Aren"`
	SKU             *string    `json:"sku" example:"P000001"`
	CategoryName    *string    `json:"category_name" example:"Beverages"`
	QuantitySold    float64    `json:"quantity_sold" example:"24"`
	GrossSales      float64    `json:"gross_sales" example:"432000"`
	Discounts       float64    `json:"discounts" example:"0"`
	NetSales        float64    `json:"net_sales" example:"432000"`
	CostOfGoodsSold float64    `json:"cost_of_goods_sold" example:"228000"`
	Profit          float64    `json:"profit" example:"204000"`
}

// SalesByProductSummary sums the sales by product report up.
type SalesByProductSummary struct {
	QuantitySold float64 `json:"quantity_sold" example:"24"`
	NetSales     float64 `json:"net_sales" example:"432000"`
	Profit       float64 `json:"profit" example:"204000"`
}

// SalesByCategoryRow is a row of the sales by category report.
type SalesByCategoryRow struct {
	CategoryName string  `json:"category_name" example:"Beverages"`
	ProductCount int64   `json:"product_count" example:"8"`
	QuantitySold float64 `json:"quantity_sold" example:"120"`
	GrossSales   float64 `json:"gross_sales" example:"2160000"`
	NetSales     float64 `json:"net_sales" example:"2100000"`
	Profit       float64 `json:"profit" example:"980000"`
}

// SalesByCategorySummary sums the sales by category report up.
type SalesByCategorySummary struct {
	QuantitySold float64 `json:"quantity_sold" example:"120"`
	GrossSales   float64 `json:"gross_sales" example:"2160000"`
	NetSales     float64 `json:"net_sales" example:"2100000"`
	Profit       float64 `json:"profit" example:"980000"`
}

// DailyPurchasesRow is a row of the daily purchases report.
type DailyPurchasesRow struct {
	Date          string  `json:"date" example:"2026-11-08"`
	PurchaseCount int64   `json:"purchase_count" example:"3"`
	ItemQuantity  float64 `json:"item_quantity" example:"60"`
	GrandTotal    float64 `json:"grand_total" example:"1925000"`
}

// DailyPurchasesSummary sums the daily purchases report up.
type DailyPurchasesSummary struct {
	PurchaseCount int64   `json:"purchase_count" example:"3"`
	ItemQuantity  float64 `json:"item_quantity" example:"60"`
	GrandTotal    float64 `json:"grand_total" example:"1925000"`
}

// PurchaseTransactionsRow is a row of the purchase transactions report.
type PurchaseTransactionsRow struct {
	ID            uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	PurchaseDate  string    `json:"purchase_date" example:"2026-11-08"`
	ReceiptNumber string    `json:"receipt_number" example:"PO/20261108/0003"`
	StaffName     string    `json:"staff_name" example:"Abigael Lestari"`
	GrandTotal    float64   `json:"grand_total" example:"1925000"`
}

// PurchaseTransactionsSummary sums the purchase transactions report up.
type PurchaseTransactionsSummary struct {
	PurchaseCount int64   `json:"purchase_count" example:"3"`
	GrandTotal    float64 `json:"grand_total" example:"1925000"`
}

// CapitalRow is a row of the inventory capital report.
type CapitalRow struct {
	ProductID    uuid.UUID `json:"product_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	ProductName  string    `json:"product_name" example:"Kopi Susu Gula Aren"`
	SKU          string    `json:"sku" example:"P000001"`
	CategoryName *string   `json:"category_name" example:"Beverages"`
	Stock        float64   `json:"stock" example:"24"`
	UnitCost     float64   `json:"unit_cost" example:"9500"`
	CapitalValue float64   `json:"capital_value" example:"228000"`
}

// CapitalSummary sums the inventory capital report up.
type CapitalSummary struct {
	TotalCapital float64 `json:"total_capital" example:"12500000"`
	TotalStock   float64 `json:"total_stock" example:"840"`
}

// FeeRow is a row of the fees on sales report.
type FeeRow struct {
	CreatedAt     time.Time `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	ReceiptNumber string    `json:"receipt_number" example:"S/20261108/0007"`
	CashierName   string    `json:"cashier_name" example:"Abigael Lestari"`
	FeeName       string    `json:"fee_name" example:"Packaging"`
	Amount        float64   `json:"amount" example:"2000"`
}

// FeeSummary sums the fees on sales report up.
type FeeSummary struct {
	TotalAmount      float64 `json:"total_amount" example:"24000"`
	TransactionCount int64   `json:"transaction_count" example:"12"`
}

// TaxReportRow is a row of the taxes report.
type TaxReportRow struct {
	Date             string   `json:"date" example:"2026-11-08"`
	TaxName          string   `json:"tax_name" example:"PPN"`
	Rate             *float64 `json:"rate" example:"11"`
	TransactionCount int64    `json:"transaction_count" example:"12"`
	TaxableAmount    float64  `json:"taxable_amount" example:"145000"`
	TaxAmount        float64  `json:"tax_amount" example:"15950"`
}

// TaxReportSummary sums the taxes report up.
type TaxReportSummary struct {
	TaxableAmount float64 `json:"taxable_amount" example:"145000"`
	TaxAmount     float64 `json:"tax_amount" example:"15950"`
}

// BranchReportRow is a row of the branch performance report.
type BranchReportRow struct {
	BranchID         uuid.UUID `json:"branch_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	BranchName       string    `json:"branch_name" example:"Head office"`
	TransactionCount int64     `json:"transaction_count" example:"12"`
	Revenue          float64   `json:"revenue" example:"4500000"`
	Profit           float64   `json:"profit" example:"1300000"`
	AverageBasket    float64   `json:"average_basket" example:"54000"`
}

// BranchReportSummary sums the branch performance report up.
type BranchReportSummary struct {
	TransactionCount int64   `json:"transaction_count" example:"12"`
	Revenue          float64 `json:"revenue" example:"4500000"`
	Profit           float64 `json:"profit" example:"1300000"`
}

// StockTransferReportRow is a row of the stock transfers report.
type StockTransferReportRow struct {
	ID             uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	TransferDate   string    `json:"transfer_date" example:"2026-11-08"`
	TransferNumber string    `json:"transfer_number" example:"TRF/20261108/0001"`
	Direction      string    `json:"direction" example:"out"`
	FromBranchName string    `json:"from_branch_name" example:"Head office"`
	ToBranchName   string    `json:"to_branch_name" example:"Balige branch"`
	ItemCount      int64     `json:"item_count" example:"4"`
	TotalQuantity  float64   `json:"total_quantity" example:"40"`
	Status         string    `json:"status" example:"completed"`
}
