package services

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

// trimNumber writes a quantity without trailing zeros (2.5, 3).
func trimNumber(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// discountOf is a discount of a type on base: a percentage of it, or a fixed amount capped at it.
func discountOf(discountType *string, value *float64, base float64) float64 {
	if discountType == nil || value == nil {
		return 0
	}
	if *discountType == "percent" {
		return round2(base * *value / 100)
	}
	return math.Min(*value, base)
}

// priceOf is the price and cost of a product for a quantity: the variant, then the wholesale tier
// replace the regular price.
func priceOf(product *models.SaleProduct, quantity float64, variantName string) (price, cost float64) {
	price, cost = product.SellingPrice, product.PurchasePrice
	for _, variant := range product.Variants {
		if variantName == "" || !strings.EqualFold(variant.Name, variantName) {
			continue
		}
		if variant.SellingPrice != nil {
			price = *variant.SellingPrice
		}
		if variant.PurchasePrice != nil {
			cost = *variant.PurchasePrice
		}
	}
	if product.PriceType == "wholesale" {
		best := -1.0
		for _, tier := range product.WholesalePrices {
			if quantity >= tier.MinQuantity && tier.MinQuantity > best {
				best, price = tier.MinQuantity, tier.Price
			}
		}
	}
	return
}

// roundTotal rounds a total to a multiple and returns the difference.
func roundTotal(total float64, setting *models.RoundingSetting) float64 {
	if !setting.IsEnabled || setting.Multiple <= 0 {
		return 0
	}
	var rounded float64
	switch setting.Mode {
	case "up":
		rounded = math.Ceil(total/setting.Multiple) * setting.Multiple
	case "down":
		rounded = math.Floor(total/setting.Multiple) * setting.Multiple
	default:
		rounded = math.Round(total/setting.Multiple) * setting.Multiple
	}
	return round2(rounded - total)
}

// moveProductStock moves the stock of a sold product, or of its ingredients when it is a recipe: change.Change
// is the signed quantity of the product itself. Products that do not track stock are left alone.
func moveProductStock(
	ctx context.Context,
	tx pgx.Tx,
	stockRepository repositories.StockRepository,
	product *models.SaleProduct,
	change *models.StockChange,
) error {
	if len(product.Ingredients) == 0 {
		if !product.TrackStock {
			return nil
		}
		change.ProductID = product.ID
		_, err := stockRepository.ChangeStock(ctx, tx, change)
		return err
	}
	for _, ingredient := range product.Ingredients {
		if ingredient.Quantity == 0 {
			continue
		}
		part := *change
		part.ProductID = ingredient.ProductID
		part.Change = change.Change * ingredient.Quantity
		part.Reference = change.Reference + " (" + product.Name + ")"
		if _, err := stockRepository.ChangeStock(ctx, tx, &part); err != nil {
			if errors.Is(err, models.ErrProductNotFound) {
				return helper.Invalid("product_id", "Product {id} not found.", "id", ingredient.ProductID.String())
			}
			return err
		}
	}
	return nil
}

// unitCostOf is what one unit of a sold product costs: a recipe costs what its ingredients cost.
func unitCostOf(ctx context.Context, tx pgx.Tx, saleRepository repositories.SaleRepository, branchID uuid.UUID, product *models.SaleProduct, quantity float64, variantName string) (cost float64, err error) {
	if len(product.Ingredients) == 0 {
		_, cost = priceOf(product, quantity, variantName)
		return cost, nil
	}
	for _, ingredient := range product.Ingredients {
		unitCost, err := saleRepository.FindUnitCost(ctx, tx, branchID, ingredient.ProductID)
		if err != nil {
			return 0, err
		}
		cost += unitCost * ingredient.Quantity
	}
	return cost, nil
}

// mdrOf is what the payment provider keeps of an amount paid with a method (its rate in percent, and the amount).
func mdrOf(ctx context.Context, tx pgx.Tx, saleRepository repositories.SaleRepository, branchID uuid.UUID, paymentMethod string, total float64) (rate, amount float64, err error) {
	mdr, err := saleRepository.FindMDR(ctx, tx, branchID, paymentMethod)
	if err != nil || mdr == nil || mdr.MDRType == nil || mdr.MDRValue == nil {
		return 0, 0, err
	}
	if *mdr.MDRType == "percent" {
		rate = *mdr.MDRValue
	}
	return rate, discountOf(mdr.MDRType, mdr.MDRValue, total), nil
}
