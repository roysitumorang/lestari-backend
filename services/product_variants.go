package services

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// checkIngredients refuses a recipe with a product that has variants: it has no stock of its own.
func (q *productService) checkIngredients(ctx context.Context, tx pgx.Tx, request *models.Product) error {
	var ingredients []*models.Ingredient
	if len(request.Ingredients) == 0 {
		return nil
	}
	if err := json.Unmarshal(request.Ingredients, &ingredients); err != nil {
		return helper.Invalid("ingredients", "Must be valid JSON.")
	}
	productIDs := make([]uuid.UUID, 0, len(ingredients))
	for _, ingredient := range ingredients {
		if ingredient != nil {
			productIDs = append(productIDs, ingredient.ProductID)
		}
	}
	parents, err := q.productRepository.FindParents(ctx, tx, productIDs...)
	if err != nil {
		return err
	}
	if len(parents) > 0 {
		return helper.Invalid("ingredients", "Choose a variant of {product}.", "product", parents[0])
	}
	return nil
}

// createVariant adds a variant to the product request.ParentID.
func (q *productService) createVariant(ctx context.Context, tx pgx.Tx, request *models.Product) (*models.Product, error) {
	parent, err := q.productRepository.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(request.BranchID).WithProductIDs(*request.ParentID))
	if err != nil {
		if errors.Is(err, models.ErrProductNotFound) {
			err = helper.Invalid("parent_id", "Not found.")
		}
		return nil, err
	}
	if parent.ParentID != nil {
		return nil, helper.Invalid("parent_id", "A variant cannot have variants.")
	}
	if err = q.prepareParent(ctx, tx, parent, "parent_id"); err != nil {
		return nil, err
	}
	response, err := q.insertVariant(ctx, tx, parent, request)
	if err != nil {
		return nil, err
	}
	return response, q.productRepository.SetHasVariants(ctx, tx, request.UpdatedAt, parent.ID)
}

// prepareParent makes sure a product without variants can get some: stock and recipes that use it would be lost.
func (q *productService) prepareParent(ctx context.Context, tx pgx.Tx, parent *models.Product, key string) error {
	if parent.HasVariants {
		return nil
	}
	hasStock, usedIn, err := q.productRepository.LockForVariants(ctx, tx, parent.ID)
	if err != nil {
		return err
	}
	if hasStock {
		return helper.Invalid(key, "This product still has stock. Set its stock to 0 first, then give each variant its own stock.")
	}
	if usedIn != "" {
		return helper.Invalid(key, "This product is an ingredient of {product}, so it cannot have variants.", "product", usedIn)
	}
	return nil
}

// insertVariant stores a new variant with its opening stock.
func (q *productService) insertVariant(ctx context.Context, tx pgx.Tx, parent, variant *models.Product) (*models.Product, error) {
	variant.Inherit(parent)
	if variant.SKU == "" {
		sku, err := q.variantSKU(ctx, tx, parent, *variant.VariantName)
		if err != nil {
			return nil, err
		}
		variant.SKU = sku
	}
	if err := q.setBarcode(ctx, tx, variant); err != nil {
		return nil, err
	}
	response, err := q.productRepository.CreateProduct(ctx, tx, variant)
	if err != nil {
		return nil, err
	}
	return response, q.afterCreate(ctx, tx, variant, response)
}

var notInSKU = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// variantSKU is the SKU of the parent and the name of the variant: TS-RED-L.
func (q *productService) variantSKU(ctx context.Context, tx pgx.Tx, parent *models.Product, name string) (string, error) {
	base := strings.TrimRight(parent.SKU+"-"+strings.Trim(notInSKU.ReplaceAllString(strings.ToUpper(name), "-"), "-"), "-")
	sku := base
	for n := 2; ; n++ {
		exists, err := q.productRepository.SKUExists(ctx, tx, parent.BranchID, sku, nil)
		if err != nil || !exists {
			return sku, err
		}
		sku = base + "-" + strconv.Itoa(n)
	}
}

// saveVariants makes the variants of a parent those of the request: it changes the ones with an id, adds the ones
// without, and removes the rest.
func (q *productService) saveVariants(ctx context.Context, tx pgx.Tx, parent *models.Product, request []*models.ProductVariantRequest, at time.Time) error {
	existing := map[uuid.UUID]*models.ProductVariant{}
	for _, variant := range parent.Variants {
		existing[variant.ID] = variant
	}
	v := &helper.Validation{}
	names, kept := map[string]bool{}, map[uuid.UUID]bool{}
	for i, item := range request {
		var name string
		if item.ID != nil {
			variant := existing[*item.ID]
			if variant == nil || kept[variant.ID] {
				v.Add("variants", "Row {row}: this variant does not exist.", "row", i+1)
				continue
			}
			kept[variant.ID], name = true, variant.Name
		}
		if item.Name != nil {
			name = *item.Name
		}
		if name = strings.ToLower(name); names[name] {
			v.Add("variants", "Row {row}: this name is used twice.", "row", i+1)
		}
		names[name] = true
	}
	if err := v.Err(); err != nil {
		return err
	}
	var removed []uuid.UUID
	for _, variant := range parent.Variants {
		if !kept[variant.ID] {
			removed = append(removed, variant.ID)
		}
	}
	if len(removed) > 0 {
		if err := q.checkRemovable(ctx, tx, removed...); err != nil {
			return err
		}
		if _, err := q.productRepository.DeleteProducts(ctx, tx, models.NewProductFilter().WithBranchIDs(parent.BranchID).WithProductIDs(removed...), &models.Deletion{At: at, Reason: models.VariantRemoved}); err != nil {
			return err
		}
	}
	if len(request) > 0 {
		if err := q.prepareParent(ctx, tx, parent, "variants"); err != nil {
			return err
		}
	}
	for _, item := range request {
		if item.ID == nil {
			variant := item.Apply(&models.Product{IsAvailable: true, CreatedAt: at, UpdatedAt: at})
			if _, err := q.insertVariant(ctx, tx, parent, variant); err != nil {
				return err
			}
			continue
		}
		variant, err := q.productRepository.FindProduct(ctx, tx, models.NewProductFilter().WithBranchIDs(parent.BranchID).WithProductIDs(*item.ID))
		if err != nil {
			return err
		}
		item.Apply(variant).UpdatedAt = at
		if err = q.setBarcode(ctx, tx, variant); err != nil {
			return err
		}
		if _, err = q.update(ctx, tx, variant); err != nil {
			return err
		}
	}
	return q.productRepository.SetHasVariants(ctx, tx, at, parent.ID)
}

// checkRemovable refuses to remove variants that records refer to: turning them off keeps their history readable and
// their stock counted.
func (q *productService) checkRemovable(ctx context.Context, tx pgx.Tx, variantIDs ...uuid.UUID) error {
	used, err := q.productRepository.FindUsedVariants(ctx, tx, variantIDs...)
	if err != nil {
		return err
	}
	if len(used) > 0 {
		return helper.Invalid("variants", "{names}: already used in sales, stock or a recipe. Turn it off instead of removing it.", "names", strings.Join(used, ", "))
	}
	return nil
}
