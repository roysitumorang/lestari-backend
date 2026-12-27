package models

import (
	"errors"
	"time"
	"uuid"

	"github.com/goccy/go-json"
)

var (
	ErrProductNotFound = errors.New("product not found")
	// ErrProductConflict is a unique-constraint violation: another product has the same SKU or barcode, or another variant
	// of the product the same name.
	ErrProductConflict = errors.New("product with the same code or name already exists")
	// ErrProductInUse is returned when other records still reference the product.
	ErrProductInUse = errors.New("product is still used by other records")

	// ErrProductHasVariants is returned when a parent is used where only what is sold can be: choose a variant.
	ErrProductHasVariants = errors.New("product has variants")

	// MapProductSortings lists the fields a client may sort by (?sort=).
	MapProductSortings = map[string]struct{}{
		"id":               {},
		"created_at":       {},
		"updated_at":       {},
		"image_url":        {},
		"name":             {},
		"item_type":        {},
		"sku":              {},
		"barcode":          {},
		"category_id":      {},
		"unit":             {},
		"selling_price":    {},
		"purchase_price":   {},
		"price_type":       {},
		"tax_id":           {},
		"discount_type":    {},
		"discount_value":   {},
		"wholesale_prices": {},
		"track_stock":      {},
		"stock":            {},
		"minimum_stock":    {},
		"shelf_location":   {},
		"weight_grams":     {},
		"track_imei":       {},
		"units":            {},
		"ingredients":      {},
		"description":      {},
		"category.name":    {},
		"tax.name":         {},
	}
)

// VariantRemoved is the reason of a variant that was left out when its product was saved.
const VariantRemoved = "Removed from the variants of its product"

// Product is a product of the store as one branch sells it: the name, SKU, barcode, category, unit and tax are
// shared by every branch; the prices (units carry prices too), discount, stock and shelf belong to the branch.
//
// A product with variants is a parent: it is not sold itself, its price is the lowest and its stock the sum of its
// variants. A variant is a product of its own with a parent_id. It has its own name, SKU, barcode, prices, stock,
// minimum stock and availability, and takes the rest from its parent.
type Product struct {
	ID       uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	StoreID  uuid.UUID `json:"-"`
	BranchID uuid.UUID `json:"-"`
	// BranchProductID is the row that holds what belongs to the branch.
	BranchProductID uuid.UUID `json:"-"`
	// VariantRequests are the variants to save with a parent; nil leaves them as they are.
	VariantRequests []*ProductVariantRequest `json:"-"`
	ParentID        *uuid.UUID               `json:"parent_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	VariantName     *string                  `json:"variant_name" example:"Large"`
	// name, and the variant after it
	DisplayName string `json:"display_name" example:"Kopi Susu Gula Aren / Large"`
	// StockEdit is the stock an update sets.
	StockEdit       *StockEdit        `json:"-"`
	HasVariants     bool              `json:"has_variants" example:"false"`
	ImageURL        *string           `json:"image_url" example:"/uploads/kopi-susu.jpg"`
	Name            string            `json:"name" example:"Kopi Susu Gula Aren"`
	ItemType        string            `json:"item_type" example:"product" enums:"product,service"`
	SKU             string            `json:"sku" example:"P000001"`
	Barcode         *string           `json:"barcode" example:"8991234567890"`
	CategoryID      *uuid.UUID        `json:"category_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Category        *Reference        `json:"category"`
	Unit            *string           `json:"unit" example:"cup"`
	SellingPrice    float64           `json:"selling_price" example:"18000"`
	PurchasePrice   float64           `json:"purchase_price" example:"9500"`
	PriceType       string            `json:"price_type" example:"single" enums:"single,wholesale"`
	TaxID           *uuid.UUID        `json:"tax_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Tax             *Reference        `json:"tax"`
	DiscountType    *string           `json:"discount_type" example:"percent" enums:"percent,amount"`
	DiscountValue   *float64          `json:"discount_value" example:"10"`
	WholesalePrices json.RawMessage   `json:"wholesale_prices" swaggertype:"array,object"`
	TrackStock      bool              `json:"track_stock" example:"true"`
	Stock           float64           `json:"stock" example:"24"`
	MinimumStock    *float64          `json:"minimum_stock" example:"5"`
	IsAvailable     bool              `json:"is_available" example:"true"`
	ShelfLocation   *string           `json:"shelf_location" example:"A-3"`
	WeightGrams     *float64          `json:"weight_grams" example:"250"`
	TrackIMEI       bool              `json:"track_imei" example:"true"`
	Units           json.RawMessage   `json:"units" swaggertype:"array,object"`
	Variants        []*ProductVariant `json:"variants"`
	Ingredients     json.RawMessage   `json:"ingredients" swaggertype:"array,object"`
	Description     *string           `json:"description" example:"Iced milk coffee with palm sugar"`
	CreatedAt       time.Time         `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	UpdatedAt       time.Time         `json:"updated_at" example:"2026-11-08T10:32:00+07:00"`
}

// ProductVariant is a variant as its parent lists it.
type ProductVariant struct {
	ID            uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6c"`
	Name          string    `json:"name" example:"Large"`
	SKU           string    `json:"sku" example:"P000001-LARGE"`
	Barcode       *string   `json:"barcode" example:"8991234567891"`
	SellingPrice  float64   `json:"selling_price" example:"22000"`
	PurchasePrice float64   `json:"purchase_price" example:"11500"`
	Stock         float64   `json:"stock" example:"8"`
	MinimumStock  *float64  `json:"minimum_stock" example:"2"`
	IsAvailable   bool      `json:"is_available" example:"true"`
}

// ProductVariantRequest is a variant in the body of its parent. With an id it changes that variant, only the attributes
// present; without one it adds a variant.
type ProductVariantRequest struct {
	Nulls         `json:"-"`
	ID            *uuid.UUID `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6c"`
	Name          *string    `json:"name" example:"Large"`
	SKU           *string    `json:"sku" example:"P000001-LARGE"`
	Barcode       *string    `json:"barcode" example:"8991234567891"`
	SellingPrice  *float64   `json:"selling_price" example:"22000" minimum:"0"`
	PurchasePrice *float64   `json:"purchase_price" example:"11500" minimum:"0"`
	// the stock of the variant; a change is recorded in its stock history
	Stock *float64 `json:"stock" example:"8"`
	// the stock shown when it was edited: sales made since then keep counting
	StockShown   *float64 `json:"stock_shown" example:"8"`
	MinimumStock *float64 `json:"minimum_stock" example:"2" minimum:"0"`
	IsAvailable  *bool    `json:"is_available" example:"true"`
}

// Apply copies the attributes present in the request onto the variant.
func (q *ProductVariantRequest) Apply(variant *Product) *Product {
	if q.Name != nil {
		variant.VariantName = q.Name
	}
	if q.SKU != nil {
		variant.SKU = *q.SKU
	}
	if q.Barcode != nil || q.IsNull("barcode") {
		variant.Barcode = q.Barcode
	}
	if q.SellingPrice != nil {
		variant.SellingPrice = *q.SellingPrice
	}
	if q.PurchasePrice != nil {
		variant.PurchasePrice = *q.PurchasePrice
	}
	if variant.ID != uuid.Nil() {
		variant.StockEdit = NewStockEdit(q.Stock, q.StockShown)
	} else if q.Stock != nil {
		variant.Stock = *q.Stock
	}
	if q.MinimumStock != nil || q.IsNull("minimum_stock") {
		variant.MinimumStock = q.MinimumStock
	}
	if q.IsAvailable != nil {
		variant.IsAvailable = *q.IsAvailable
	}
	return variant
}

// Inherit copies what a variant takes from its parent.
func (q *Product) Inherit(parent *Product) *Product {
	q.ParentID, q.StoreID, q.BranchID = &parent.ID, parent.StoreID, parent.BranchID
	q.ImageURL, q.Name, q.ItemType, q.CategoryID, q.Unit = parent.ImageURL, parent.Name, parent.ItemType, parent.CategoryID, parent.Unit
	q.TaxID, q.TrackStock, q.TrackIMEI, q.WeightGrams = parent.TaxID, parent.TrackStock, parent.TrackIMEI, parent.WeightGrams
	q.PriceType, q.WholesalePrices, q.DiscountType, q.DiscountValue = parent.PriceType, parent.WholesalePrices, parent.DiscountType, parent.DiscountValue
	q.ShelfLocation, q.Ingredients, q.Description = parent.ShelfLocation, parent.Ingredients, parent.Description
	// the other units have barcodes of their own: they stay with the parent
	q.Units = json.RawMessage("[]")
	return q
}

// ProductRequest is the body of POST /products and PUT /products/{id}. On update only the attributes present are changed;
// an attribute sent as null clears an optional value.
type ProductRequest struct {
	Nulls `json:"-"`
	// makes the product a variant of another one; it cannot be changed later
	ParentID        *uuid.UUID      `json:"parent_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	VariantName     *string         `json:"variant_name" example:"Large"`
	ImageURL        *string         `json:"image_url" example:"/uploads/kopi-susu.jpg"`
	Name            *string         `json:"name" example:"Kopi Susu Gula Aren"`
	ItemType        *string         `json:"item_type" example:"product" enums:"product,service"`
	SKU             *string         `json:"sku" example:"P000001"`
	Barcode         *string         `json:"barcode" example:"8991234567890"`
	CategoryID      *uuid.UUID      `json:"category_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	Unit            *string         `json:"unit" example:"cup"`
	SellingPrice    *float64        `json:"selling_price" example:"18000" minimum:"0"`
	PurchasePrice   *float64        `json:"purchase_price" example:"9500" minimum:"0"`
	PriceType       *string         `json:"price_type" example:"single" enums:"single,wholesale"`
	TaxID           *uuid.UUID      `json:"tax_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	DiscountType    *string         `json:"discount_type" example:"percent" enums:"percent,amount"`
	DiscountValue   *float64        `json:"discount_value" example:"10" minimum:"0"`
	WholesalePrices json.RawMessage `json:"wholesale_prices" swaggertype:"array,object"`
	TrackStock      *bool           `json:"track_stock" example:"true"`
	// the stock; a change is recorded in the stock history. Ignored for a product with variants
	Stock *float64 `json:"stock" example:"24"`
	// the stock shown when it was edited: sales made since then keep counting
	StockShown    *float64        `json:"stock_shown" example:"24"`
	MinimumStock  *float64        `json:"minimum_stock" example:"5" minimum:"0"`
	IsAvailable   *bool           `json:"is_available" example:"true"`
	ShelfLocation *string         `json:"shelf_location" example:"A-3"`
	WeightGrams   *float64        `json:"weight_grams" example:"250" minimum:"0"`
	TrackIMEI     *bool           `json:"track_imei" example:"true"`
	Units         json.RawMessage `json:"units" swaggertype:"array,object"`
	// the variants of a parent, all of them: one that is left out is removed
	Variants    []*ProductVariantRequest `json:"variants"`
	Ingredients json.RawMessage          `json:"ingredients" swaggertype:"array,object"`
	Description *string                  `json:"description" example:"Iced milk coffee with palm sugar"`
}

// Apply copies the attributes present in the request onto the product.
func (q *ProductRequest) Apply(product *Product) *Product {
	if q.ImageURL != nil || q.IsNull("image_url") {
		product.ImageURL = q.ImageURL
	}
	if q.Name != nil {
		product.Name = *q.Name
	}
	if q.ItemType != nil {
		product.ItemType = *q.ItemType
	}
	if q.SKU != nil {
		product.SKU = *q.SKU
	}
	if q.Barcode != nil || q.IsNull("barcode") {
		product.Barcode = q.Barcode
	}
	if q.CategoryID != nil || q.IsNull("category_id") {
		product.CategoryID = q.CategoryID
	}
	if q.Unit != nil || q.IsNull("unit") {
		product.Unit = q.Unit
	}
	if q.SellingPrice != nil {
		product.SellingPrice = *q.SellingPrice
	}
	if q.PurchasePrice != nil {
		product.PurchasePrice = *q.PurchasePrice
	}
	if q.PriceType != nil {
		product.PriceType = *q.PriceType
	}
	if q.TaxID != nil || q.IsNull("tax_id") {
		product.TaxID = q.TaxID
	}
	if q.DiscountType != nil || q.IsNull("discount_type") {
		product.DiscountType = q.DiscountType
	}
	if q.DiscountValue != nil || q.IsNull("discount_value") {
		product.DiscountValue = q.DiscountValue
	}
	if q.WholesalePrices != nil {
		product.WholesalePrices = q.WholesalePrices
	}
	if q.TrackStock != nil {
		product.TrackStock = *q.TrackStock
	}
	if product.ID != uuid.Nil() {
		product.StockEdit = NewStockEdit(q.Stock, q.StockShown)
	} else if q.Stock != nil {
		product.Stock = *q.Stock
	}
	if q.MinimumStock != nil || q.IsNull("minimum_stock") {
		product.MinimumStock = q.MinimumStock
	}
	if q.ShelfLocation != nil || q.IsNull("shelf_location") {
		product.ShelfLocation = q.ShelfLocation
	}
	if q.WeightGrams != nil || q.IsNull("weight_grams") {
		product.WeightGrams = q.WeightGrams
	}
	if q.TrackIMEI != nil {
		product.TrackIMEI = *q.TrackIMEI
	}
	if q.Units != nil {
		product.Units = q.Units
	}
	if q.Variants != nil {
		product.VariantRequests = q.Variants
	}
	if q.VariantName != nil {
		product.VariantName = q.VariantName
	}
	if q.IsAvailable != nil {
		product.IsAvailable = *q.IsAvailable
	}
	if q.Ingredients != nil {
		product.Ingredients = q.Ingredients
	}
	if q.Description != nil || q.IsNull("description") {
		product.Description = q.Description
	}
	return product
}

// ProductFilter selects products; build it with NewProductFilter().With…().
type ProductFilter struct {
	ProductIDs,
	BranchIDs []uuid.UUID
	ItemType    *string
	CategoryID  *uuid.UUID
	StockStatus string
	// Sellable selects what is sold and has stock: products without variants, and the variants of the others. Without
	// it, and without ids or a SKU, the filter selects products without variants and parents.
	Sellable bool
	// SKU matches the import key exactly, ignoring case.
	SKU      string
	Keyword  string
	Sortings []Sorting
	Limit,
	Page int64
}

func NewProductFilter() *ProductFilter {
	return &ProductFilter{}
}

func (q *ProductFilter) WithProductIDs(productIDs ...uuid.UUID) *ProductFilter {
	q.ProductIDs = productIDs
	return q
}

func (q *ProductFilter) WithBranchIDs(branchIDs ...uuid.UUID) *ProductFilter {
	q.BranchIDs = branchIDs
	return q
}

func (q *ProductFilter) WithItemType(itemType string) *ProductFilter {
	q.ItemType = &itemType
	return q
}

func (q *ProductFilter) WithCategoryID(categoryID uuid.UUID) *ProductFilter {
	q.CategoryID = &categoryID
	return q
}

func (q *ProductFilter) WithStockStatus(stockStatus string) *ProductFilter {
	q.StockStatus = stockStatus
	return q
}

func (q *ProductFilter) WithSellable(sellable bool) *ProductFilter {
	q.Sellable = sellable
	return q
}

func (q *ProductFilter) WithSKU(sKU string) *ProductFilter {
	q.SKU = sKU
	return q
}

func (q *ProductFilter) WithKeyword(keyword string) *ProductFilter {
	q.Keyword = keyword
	return q
}

func (q *ProductFilter) WithSortings(sortings ...Sorting) *ProductFilter {
	q.Sortings = sortings
	return q
}

func (q *ProductFilter) WithLimit(limit int64) *ProductFilter {
	q.Limit = limit
	return q
}

// WithPage sets the 1-based page.
func (q *ProductFilter) WithPage(page int64) *ProductFilter {
	q.Page = page
	return q
}
