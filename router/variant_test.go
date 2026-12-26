package router

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/roysitumorang/lestari-backend/helper"
)

// TestIntegrationVariants covers products whose variants have their own stock, from the form to the reports.
func TestIntegrationVariants(t *testing.T) {
	h := setup(t)
	owner := h.token
	code := strings.ToUpper(uuid.New().String()[24:])
	variantsOf := func(product map[string]any) map[string]map[string]any {
		response := map[string]map[string]any{}
		for _, item := range product["variants"].([]any) {
			variant := item.(map[string]any)
			response[variant["name"].(string)] = variant
		}
		return response
	}
	shirt := dataOf(h.json("POST", "/products", map[string]any{"name": "Shirt " + code, "sku": code, "stock": 99, "variants": []any{
		map[string]any{"name": "M", "selling_price": 50000, "purchase_price": 30000, "stock": 12, "minimum_stock": 2},
		map[string]any{"name": "Red / L", "selling_price": 55000, "purchase_price": 32000, "stock": 8, "barcode": "B" + code},
	}}, 201))
	pid := shirt["id"].(string)
	show := func() map[string]any {
		t.Helper()
		return dataOf(h.json("GET", "/products/"+pid, nil, 200))
	}
	stocks := func(m, l float64) {
		t.Helper()
		product := show()
		if v := variantsOf(product); number(v["M"], "stock") != m || number(v["Red / L"], "stock") != l || number(product, "stock") != m+l {
			t.Errorf("stock = %v (M %v, L %v), want %v and %v", product["stock"], v["M"]["stock"], v["Red / L"]["stock"], m, l)
		}
	}
	variants := variantsOf(shirt)
	m, l := variants["M"]["id"].(string), variants["Red / L"]["id"].(string)
	if shirt["has_variants"] != true || number(shirt, "selling_price") != 50000 || variants["Red / L"]["sku"] != code+"-RED-L" {
		t.Errorf("created: %v", shirt)
	}
	stocks(12, 8)
	if barcode, _ := variants["M"]["barcode"].(string); !helper.IsEAN13(barcode) || !strings.HasPrefix(barcode, helper.StoreBarcodePrefix) || shirt["barcode"] != nil {
		t.Errorf("generated barcode: %v, of the parent %v", variants["M"]["barcode"], shirt["barcode"])
	}
	h.json("POST", "/products", map[string]any{"name": "Same barcode", "selling_price": 1, "barcode": "B" + code}, 409)

	// the list shows the parent, the choice of what to sell shows its variants; both find a barcode
	if list := rows(h.json("GET", "/products?q=B"+code, nil, 200)); len(list) != 1 || list[0].(map[string]any)["id"] != pid {
		t.Errorf("list: %v", list)
	}
	list := rows(h.json("GET", "/products?sellable=1&sort=name&q="+code, nil, 200))
	if len(list) != 2 || list[0].(map[string]any)["display_name"] != "Shirt "+code+" / M" {
		t.Errorf("sellable: %v", list)
	}

	// a sale takes the stock of the variant and stores its price, cost and name
	sale := dataOf(h.json("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": l, "quantity": 3}}}, 201))
	item := sale["items"].([]any)[0].(map[string]any)
	if item["product_name"] != "Shirt "+code || item["variant_name"] != "Red / L" || number(item, "unit_price") != 55000 {
		t.Errorf("sale item: %v", item)
	}
	stocks(12, 5)
	h.json("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": l, "quantity": 6}}}, 422)
	h.json("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": pid, "quantity": 1}}}, 422)
	h.json("POST", "/sales/"+sale["id"].(string)+"/returns", map[string]any{"items": []any{map[string]any{"product_id": l, "quantity": 1}}}, 201)
	stocks(12, 6)

	// goods bought are typed over the stock of a variant; that of the parent is their sum
	h.json("PUT", "/products/"+pid, map[string]any{"stock": 999, "variants": []any{
		map[string]any{"id": m, "stock": 24, "stock_shown": 12, "purchase_price": 32000},
		map[string]any{"id": l, "stock": 6, "stock_shown": 6},
	}}, 200)
	stocks(24, 6)
	if v := variantsOf(show())["M"]; number(v, "purchase_price") != 32000 {
		t.Errorf("cost: %v", v)
	}
	history := func(id string) []any {
		return dataOf(h.json("GET", "/inventory/stocks/"+id+"/movements", nil, 200))["rows"].([]any)
	}
	if last := history(m)[0].(map[string]any); last["reference"] != "Product edit" || number(last, "quantity_change") != 12 || number(last, "unit_cost") != 32000 {
		t.Errorf("history of the edit: %v", last)
	}
	if n := len(history(l)); n != 3 {
		t.Errorf("an unchanged stock was recorded: %d movements", n)
	}
	// opnames take a variant, not the parent
	h.json("POST", "/stock-opnames", map[string]any{"items": []any{map[string]any{"product_id": pid, "physical_stock": 1}}}, 422)

	// the parent passes its name on; variants change by id, and one without sales can go
	h.json("PUT", "/products/"+pid, map[string]any{"name": "Tee " + code, "variants": []any{
		map[string]any{"id": m, "selling_price": 51000},
		map[string]any{"id": l, "name": "L"},
		map[string]any{"name": "S", "selling_price": 45000, "stock": 1},
	}}, 200)
	product := show()
	variants = variantsOf(product)
	if len(variants) != 3 || number(variants["M"], "selling_price") != 51000 || number(variants["M"], "stock") != 24 || variants["L"]["id"] != l || number(product, "selling_price") != 45000 {
		t.Errorf("updated: %v", product)
	}
	if got := dataOf(h.json("GET", "/products/"+m, nil, 200)); got["display_name"] != "Tee "+code+" / M" || got["parent_id"] != pid {
		t.Errorf("variant: %v", got)
	}
	keep := []any{map[string]any{"id": m}, map[string]any{"id": l}}
	h.json("PUT", "/products/"+pid, map[string]any{"variants": keep}, 200)
	if n := len(variantsOf(show())); n != 2 {
		t.Errorf("%d variants after removing one", n)
	}
	h.json("PUT", "/products/"+pid, map[string]any{"variants": keep[:1]}, 422)
	h.json("DELETE", "/products/"+l, nil, 422)
	h.json("PUT", "/products/"+pid, map[string]any{"variants": append(keep, map[string]any{"name": "m"})}, 422)
	h.json("PUT", "/products/"+pid, map[string]any{"name": "Tee 2 " + code}, 200)
	if n := len(variantsOf(show())); n != 2 {
		t.Errorf("%d variants after a change without them", n)
	}

	// one that is turned off is not sold
	h.json("PUT", "/products/"+m, map[string]any{"is_available": false}, 200)
	h.json("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": m, "quantity": 1}}}, 422)

	// the report has a row per variant, or per product
	for query, want := range map[string]string{"": "Shirt " + code + " / Red / L", "&group_by=product": "Shirt " + code} {
		list = rows(h.json("GET", "/reports/sales-by-product?q="+code+query, nil, 200))
		if len(list) != 1 || list[0].(map[string]any)["product_name"] != want {
			t.Errorf("report %q: %v", query, list)
		}
	}

	// a product with stock or in a recipe cannot get variants; without them it can
	plain := dataOf(h.json("POST", "/products", map[string]any{"name": "Plain " + code, "selling_price": 1000, "stock": 5}, 201))["id"].(string)
	size := map[string]any{"variants": []any{map[string]any{"name": "One size"}}}
	h.json("PUT", "/products/"+plain, size, 422)
	h.json("POST", "/inventory/stocks/"+plain+"/adjustments", map[string]any{"mode": "set", "quantity": 0}, 200)
	recipe := dataOf(h.json("POST", "/products", map[string]any{"name": "Set " + code, "selling_price": 1000, "ingredients": []any{map[string]any{"product_id": plain, "quantity": 1}}}, 201))["id"].(string)
	h.json("PUT", "/products/"+plain, size, 422)
	h.json("DELETE", "/products/"+recipe, nil, 204)
	h.json("PUT", "/products/"+plain, size, 200)
	h.json("POST", "/products", map[string]any{"name": "Set 2 " + code, "selling_price": 1000, "ingredients": []any{map[string]any{"product_id": plain, "quantity": 1}}}, 422)
	h.json("PUT", "/products/"+plain, map[string]any{"variants": []any{}}, 200)
	if got := dataOf(h.json("GET", "/products/"+plain, nil, 200)); got["has_variants"] != false {
		t.Errorf("without variants again: %v", got)
	}

	// the phone gets the parent and its variants, and sells a variant offline
	h.signIn("kasir@lestari.id")
	found := 0
	for _, item := range dataOf(h.json("GET", "/sync", nil, 200))["products"].([]any) {
		row := item.(map[string]any)
		if row["id"] == pid && row["has_variants"] == true || row["parent_id"] == pid && row["variant_name"] != nil {
			found++
		}
	}
	if found != 3 {
		t.Errorf("%d of 3 rows downloaded", found)
	}
	saleID := uuid.New().String()
	status, message := h.upload(map[string]any{"sales": []any{map[string]any{"id": saleID, "receipt_number": "V-" + code, "created_at": time.Now().Format(time.RFC3339Nano), "payment_method": "cash", "grand_total": 55000, "paid_amount": 55000,
		"items": []any{map[string]any{"product_id": l, "quantity": 1, "unit_price": 55000}}}}})
	if status[saleID] != "created" {
		t.Errorf("offline sale: %v %v", status, message)
	}
	h.token = owner

	// the export can be imported again, and the parent takes its variants along
	if got := number(variantsOf(show())["L"], "stock"); got != 5 {
		t.Errorf("stock after the offline sale: %v", got)
	}
	copied := dataOf(h.json("POST", "/products/"+pid+"/duplicate", nil, 201))
	if len(variantsOf(copied)) != 2 || number(copied, "stock") != 0 {
		t.Errorf("copy: %v", copied)
	}
	h.json("DELETE", "/products/"+pid, nil, 204)
	h.json("GET", "/products/"+m, nil, 404)
}
