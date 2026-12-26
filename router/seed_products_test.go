package router

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-json"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/seeds"
)

func TestSeedProducts(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	write := func(content string) string {
		name := filepath.Join(t.TempDir(), "products.csv")
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	count := func(query string) (n int) {
		if err := h.a.DB.QueryRow(ctx, query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	const products, categories = "SELECT COUNT(1) FROM products", "SELECT COUNT(1) FROM categories"
	head := "name,category,unit,selling_price,purchase_price,stock\n"
	before, categoriesBefore := count(products), count(categories)

	// one bad row: nothing is saved
	if _, err := seeds.Products(ctx, h.a, seeds.DemoEmail, write(head+"Seed One,Seed New,60ml,10000,7500,20\nSeed Two,Seed New,60ml,abc,1,1\n")); err == nil || !strings.HasPrefix(err.Error(), "row 3") {
		t.Fatalf("bad row: %v", err)
	}
	if _, err := seeds.Products(ctx, h.a, seeds.DemoEmail, write(head+"Seed One,,,1,1,1\nseed one,,,1,1,1\n")); err == nil {
		t.Fatal("a name twice in the file was accepted")
	}
	if _, err := seeds.Products(ctx, h.a, "kasir@lestari.id", write(head+"Seed One,,,1,1,1\n")); err == nil {
		t.Fatal("a cashier is not an owner")
	}
	if count(products) != before || count(categories) != categoriesBefore {
		t.Fatal("a refused file changed the store")
	}

	file := write("name,category,unit,selling_price,purchase_price,stock,barcode\nseed  one,Seed New,60ml,10000,7500.5,20,8991234567890\nSeed Two,seed new,strip,5000,2200,0\nSeed Three,drinks,,4000,2300,3\n")
	info, err := seeds.Products(ctx, h.a, seeds.DemoEmail, file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Products != 3 || info.Categories != 1 || info.Skipped != 0 {
		t.Fatalf("%+v", info)
	}
	var unit, category, barcode string
	var stock, cost, moved float64
	if err = h.a.DB.QueryRow(ctx, `SELECT p.unit, c.name, p.barcode, bp.stock, bp.purchase_price, (SELECT SUM(m.quantity_change) FROM stock_movements m WHERE m.product_id = p.id)
	FROM products p
	JOIN categories c ON c.id = p.category_id
	JOIN branch_products bp ON bp.product_id = p.id AND bp.stock > 0
	WHERE p.name = 'Seed One'`).Scan(&unit, &category, &barcode, &stock, &cost, &moved); err != nil {
		t.Fatal(err)
	}
	if unit != "60ml" || category != "Seed New" || !helper.IsEAN13(barcode) || !strings.HasPrefix(barcode, "200") || stock != 20 || cost != 7500.5 || moved != 20 {
		t.Fatal(unit, category, barcode, stock, cost, moved)
	}
	// again: everything is there already
	if info, err = seeds.Products(ctx, h.a, seeds.DemoEmail, file); err != nil || info.Products != 0 || info.Skipped != 3 {
		t.Fatalf("%+v %v", info, err)
	}
}

func TestProductNamesAreNormalized(t *testing.T) {
	h := setup(t)
	send := func(method, path, body string) map[string]any {
		code, raw, _ := h.call(method, path, strings.NewReader(body), "application/json")
		if code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, code, raw)
		}
		var response struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &response); err != nil {
			t.Fatal(err)
		}
		return response.Data
	}
	product := send("POST", "/products", `{"name":"kaos  polos spf50","selling_price":1,"variants":[{"name":"merah / xl","selling_price":1}]}`)
	id, _ := product["id"].(string)
	variants, _ := product["variants"].([]any)
	if variant, _ := variants[0].(map[string]any); product["name"] != "Kaos Polos SPF50" || variant["name"] != "Merah / XL" {
		t.Fatal(product["name"], variants)
	}
	if product = send("PUT", "/products/"+id, `{"name":"obh combi 60ML"}`); product["name"] != "OBH Combi 60ml" {
		t.Fatal(product["name"])
	}
}
