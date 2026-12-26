package router

import (
	"sync"
	"testing"
)

// TestStockEdit covers a stock typed over in the product form while a phone sells the same product.
func TestStockEdit(t *testing.T) {
	h := setup(t)
	create := func(body map[string]any) string {
		body["selling_price"], body["purchase_price"] = 10000, 6000
		return dataOf(h.json("POST", "/products", body, 201))["id"].(string)
	}
	stock := func(id string) float64 { return number(dataOf(h.json("GET", "/products/"+id, nil, 200)), "stock") }
	sell := func(id string, quantity int) {
		h.json("POST", "/sales", map[string]any{"items": []any{map[string]any{"product_id": id, "quantity": quantity}}}, 201)
	}

	// the form showed 10, 2 are sold meanwhile, 12 are added: 20 and not 22
	id := create(map[string]any{"name": "Stock edit", "stock": 10})
	sell(id, 2)
	h.json("PUT", "/products/"+id, map[string]any{"stock": 22, "stock_shown": 10}, 200)
	if got := stock(id); got != 20 {
		t.Errorf("stock %v, want 20", got)
	}
	// without stock_shown the stock becomes what was sent; saving the form without a change records nothing
	h.json("PUT", "/products/"+id, map[string]any{"stock": 15}, 200)
	h.json("PUT", "/products/"+id, map[string]any{"stock": 15, "stock_shown": 15, "name": "Stock edit 2"}, 200)
	if rows := dataOf(h.json("GET", "/inventory/stocks/"+id+"/movements", nil, 200))["rows"].([]any); stock(id) != 15 || len(rows) != 4 {
		t.Errorf("stock %v, %d movements, want 15 and 4", stock(id), len(rows))
	}
	h.json("PUT", "/products/"+id, map[string]any{"stock": "many"}, 422)

	// sales and edits at the same time all count
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { sell(id, 1) })
		wg.Go(func() { h.json("PUT", "/products/"+id, map[string]any{"stock": 17, "stock_shown": 15}, 200) })
	}
	wg.Wait()
	if got := stock(id); got != 25 {
		t.Errorf("after 10 sales and 10 edits: stock %v, want 25", got)
	}

	// stock can go to 0 and the product get variants in one save
	h.json("PUT", "/products/"+id, map[string]any{"stock": 0, "variants": []any{map[string]any{"name": "S", "selling_price": 10000, "stock": 7}}}, 200)
	if got := stock(id); got != 7 {
		t.Errorf("stock of the variants %v, want 7", got)
	}
	// a service has no stock
	service := create(map[string]any{"name": "Stock edit service", "item_type": "service"})
	h.json("PUT", "/products/"+service, map[string]any{"stock": 5}, 200)
	if got := stock(service); got != 0 {
		t.Errorf("stock of a service: %v", got)
	}
}
