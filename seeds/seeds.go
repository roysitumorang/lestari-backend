// Package seeds creates a demo store with realistic data by calling the HTTP API,
// so the demo also exercises the real business rules (pricing, stock, purchases).
package seeds

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"math/rand"
	"net/http/httptest"
	"time"

	"github.com/goccy/go-json"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/services"
)

type Info struct {
	Email, Password string
	StoreID         string
}

const (
	DemoEmail    = "demo@lestari.id"
	DemoPassword = "demo12345"
)

type client struct {
	ctx    context.Context
	app    *fiber.App
	prefix string
	token  string
	branch string
	err    error
}

func (c *client) do(method, path string, body any) map[string]any {
	if c.err != nil {
		return nil
	}
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(c.ctx, method, c.prefix+path, r)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	if c.branch != "" {
		req.Header.Set("X-Branch-Id", c.branch)
	}
	res, err := c.app.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	if err != nil {
		c.err = fmt.Errorf("%s %s: %w", method, path, err)
		return nil
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		c.err = fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, raw)
		return nil
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	if d, ok := out["data"].(map[string]any); ok {
		return d
	}
	return out
}

// b64 encodes a password the way clients send it.
func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func id(m map[string]any) string {
	if m == nil {
		return ""
	}
	v, _ := m["id"].(string)
	return v
}

// Deps is what the seeder needs from the application.
type Deps struct {
	DB           *pgxpool.Pool
	Cfg          config.Config
	Auth         *middlewares.Service
	LoginService services.AuthService
}

// Demo creates (or recreates) the demo store.
func Demo(ctx context.Context, app *fiber.App, a Deps) (Info, error) {
	info := Info{Email: DemoEmail, Password: DemoPassword}
	// remove a previous demo store
	if _, err := a.DB.Exec(ctx, `DELETE FROM stores WHERE id IN (SELECT store_id FROM users WHERE email = $1)`, DemoEmail); err != nil {
		return info, err
	}
	var userID string
	err := pgx.BeginFunc(ctx, a.DB, func(tx pgx.Tx) error {
		user, store, err := a.LoginService.Provision(ctx, tx, &models.Provision{StoreName: "Apotik Lestari", OwnerName: "Abigael Lestari", Email: DemoEmail, Password: DemoPassword, Phone: "+6281234567890", At: time.Now()})
		if err != nil {
			return err
		}
		userID, info.StoreID = user.String(), store.String()
		return nil
	})
	if err != nil {
		return info, err
	}
	tok, err := a.Auth.Issue(ctx, userID, info.StoreID, true)
	if err != nil {
		return info, err
	}
	c := &client{ctx: ctx, app: app, prefix: a.Cfg.APIPrefix, token: tok.AccessToken}
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // deterministic sample data, not security-sensitive
	now := time.Now().In(helper.Location)

	// ---------- settings ----------
	var province, city string
	if err := a.DB.QueryRow(ctx, `SELECT p.id, c.id FROM provinces p JOIN cities c ON c.province_id = p.id WHERE p.code = '12' AND c.name = 'KABUPATEN TOBA'`).Scan(&province, &city); err != nil {
		return info, err
	}
	c.do("PUT", "/settings/store", map[string]any{"name": "Apotik Lestari", "owner_name": "Abigael Lestari", "phone": "+6281234567890", "address": "Jl. Sisingamangaraja No. 12, Balige",
		"business_type": "Pharmacy & beauty", "province_id": province, "city_id": city, "latitude": 2.3333, "longitude": 99.0667, "motto": "Sehat bersama Lestari"})

	// ---------- master data ----------
	cats := map[string]string{}
	for i, n := range []string{"Medicine", "Vitamins", "Personal care", "Drinks", "Medical devices"} {
		cats[n] = id(c.do("POST", "/categories", map[string]any{"name": n, "sort_order": i + 1}))
	}
	tax := id(c.do("POST", "/taxes", map[string]any{"name": "VAT 11%", "rate": 11}))
	_ = tax
	c.do("POST", "/discounts", map[string]any{"name": "5% off", "type": "percent", "value": 5})
	c.do("POST", "/discounts", map[string]any{"name": "Rp 2.000 off", "type": "amount", "value": 2000})
	packing := id(c.do("POST", "/fees", map[string]any{"name": "Packaging", "amount_type": "amount", "amount": 1000}))

	type prod struct {
		name, cat, unit string
		price, cost     float64
		stock, min      float64
	}
	prods := []prod{
		{"Paracetamol 500mg strip", "Medicine", "strip", 6000, 3500, 120, 20}, {"Amoxicillin 500mg strip", "Medicine", "strip", 15000, 9800, 60, 10},
		{"Ibuprofen 400mg strip", "Medicine", "strip", 9000, 5600, 80, 15}, {"Antacid syrup 100ml", "Medicine", "bottle", 18500, 12000, 35, 8},
		{"Cough syrup 60ml", "Medicine", "bottle", 22000, 14500, 40, 8}, {"Vitamin C 1000mg (10)", "Vitamins", "tube", 45000, 31000, 50, 10},
		{"Multivitamin kids syrup", "Vitamins", "bottle", 38000, 26000, 25, 5}, {"Vitamin D3 1000IU (30)", "Vitamins", "bottle", 85000, 60000, 18, 5},
		{"Hand sanitizer 100ml", "Personal care", "bottle", 15000, 8000, 70, 10}, {"Face mask (50 pcs)", "Personal care", "box", 35000, 21000, 45, 10},
		{"Baby oil 100ml", "Personal care", "bottle", 24000, 16000, 30, 6}, {"Mineral water 600ml", "Drinks", "bottle", 4000, 2300, 200, 48},
		{"Isotonic drink 500ml", "Drinks", "bottle", 8000, 5200, 96, 24}, {"Digital thermometer", "Medical devices", "pcs", 45000, 28000, 12, 3},
		{"Blood pressure monitor", "Medical devices", "pcs", 420000, 310000, 4, 2},
	}
	var productIDs []string
	left := map[string]float64{} // stock the seed may still sell
	for i, p := range prods {
		body := map[string]any{"name": p.name, "category_id": cats[p.cat], "unit": p.unit, "selling_price": p.price, "purchase_price": p.cost, "stock": p.stock,
			"minimum_stock": p.min, "barcode": fmt.Sprintf("899%010d", 1000+i)}
		if p.cat == "Drinks" {
			body["price_type"] = "wholesale"
			body["wholesale_prices"] = []any{map[string]any{"min_quantity": 12, "price": p.price * 0.9}, map[string]any{"min_quantity": 24, "price": p.price * 0.85}}
		}
		pid := id(c.do("POST", "/products", body))
		productIDs = append(productIDs, pid)
		left[pid] = p.stock - p.min // keep some stock on the shelf
	}
	c.do("POST", "/products", map[string]any{"name": "Elastic knee support", "category_id": cats["Medical devices"], "unit": "pcs", "variants": []any{
		map[string]any{"name": "M", "selling_price": 55000, "purchase_price": 36000, "stock": 12, "minimum_stock": 3, "barcode": "8990000002001"},
		map[string]any{"name": "L", "selling_price": 58000, "purchase_price": 38000, "stock": 8, "minimum_stock": 3, "barcode": "8990000002002"},
		map[string]any{"name": "XL", "selling_price": 62000, "purchase_price": 41000, "stock": 2, "minimum_stock": 3, "barcode": "8990000002003"},
	}})
	c.do("POST", "/products", map[string]any{"name": "Blood pressure check", "item_type": "service", "selling_price": 10000, "category_id": cats["Medical devices"]})

	c.do("POST", "/staff", map[string]any{"name": "Vina Pazary", "email": "kasir@lestari.id", "password": b64("kasir12345"), "role": "cashier", "phone": "+6281299990001"})

	// ---------- purchases ----------
	c.do("POST", "/purchases", map[string]any{"purchase_date": now.AddDate(0, 0, -20).Format("2006-01-02"), "invoice_number": "KF-88231", "payment_method": "bank_transfer", "note": "PT Kimia Farma Trading",
		"items": []any{map[string]any{"product_id": productIDs[0], "quantity": 50, "unit_cost": 3400}, map[string]any{"product_id": productIDs[2], "quantity": 30, "unit_cost": 5500}}})
	c.do("POST", "/purchases", map[string]any{"purchase_date": now.AddDate(0, 0, -8).Format("2006-01-02"), "invoice_number": "MS-1029", "payment_method": "cash",
		"items": []any{map[string]any{"product_id": productIDs[5], "quantity": 40, "unit_cost": 30500}, map[string]any{"product_id": productIDs[9], "quantity": 20, "unit_cost": 20500}}})

	// ---------- sales over the last 30 days ----------
	var drawer string
	if d := c.do("GET", "/cash-drawers", nil); d != nil {
		if arr, ok := d["rows"].([]any); ok && len(arr) > 0 {
			drawer, _ = arr[0].(map[string]any)["id"].(string)
		}
	}
	methods := []string{"cash", "cash", "cash", "qris", "debit", "e_wallet"}
	for day := 29; day >= 0 && c.err == nil; day-- {
		date := now.AddDate(0, 0, -day)
		var shift string
		if day <= 6 {
			shift = id(c.do("POST", "/shifts", map[string]any{"cash_drawer_id": drawer, "opening_cash": 200000, "opening_denominations": countCash(200000)}))
			c.do("POST", fmt.Sprintf("/shifts/%s/expenses", shift), map[string]any{"amount": 15000, "description": "Drinking water"})
		}
		n := 2 + rng.Intn(5)
		for range n {
			at := time.Date(date.Year(), date.Month(), date.Day(), 8+rng.Intn(13), rng.Intn(60), rng.Intn(60), 0, helper.Location)
			if at.After(now) {
				at = now.Add(-time.Duration(rng.Intn(3600)) * time.Second)
			}
			var items []any
			for range 1 + rng.Intn(3) {
				pid := productIDs[rng.Intn(len(productIDs))]
				q := float64(1 + rng.Intn(3))
				if left[pid] < q {
					continue
				}
				left[pid] -= q
				items = append(items, map[string]any{"product_id": pid, "quantity": q})
			}
			if len(items) == 0 {
				continue
			}
			body := map[string]any{"created_at": at.Format(time.RFC3339), "payment_method": methods[rng.Intn(len(methods))], "items": items}
			if rng.Intn(8) == 0 {
				body["fee_ids"] = []any{packing}
			}
			if shift != "" {
				body["shift_id"] = shift
			}
			c.do("POST", "/sales", body)
		}
		if shift != "" && day > 0 {
			closing := map[string]any{}
			if d := c.do("GET", "/reports/shifts/"+shift, nil); d != nil {
				expected, _ := d["expected_cash"].(float64)
				counted := int64(expected) / 100 * 100
				if day == 2 {
					counted -= 2000
				}
				if float64(counted) != expected {
					closing["difference_reason"] = "Wrong change"
				}
				closing["actual_cash"], closing["closing_denominations"] = counted, countCash(counted)
			}
			c.do("POST", fmt.Sprintf("/shifts/%s/close", shift), closing)
		}
	}
	// a customer returns one of the items
	big := c.do("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": productIDs[11], "quantity": 48}, map[string]any{"product_id": productIDs[9], "quantity": 5}}})
	c.do("POST", fmt.Sprintf("/sales/%s/returns", id(big)), map[string]any{"items": []any{map[string]any{"product_id": productIDs[9], "quantity": 1}}, "reason": "Damaged box"})

	// a purchase return
	if pu := c.do("GET", "/purchases?per_page=1", nil); pu != nil {
		if arr, ok := pu["rows"].([]any); ok && len(arr) > 0 {
			first := arr[0].(map[string]any)
			if full := c.do("GET", fmt.Sprintf("/purchases/%v", first["id"]), nil); full != nil {
				if items, ok := full["items"].([]any); ok && len(items) > 0 {
					it := items[0].(map[string]any)
					c.do("POST", fmt.Sprintf("/purchases/%v/returns", first["id"]), map[string]any{"refund_method": "cash", "reason": "Expired batch",
						"items": []any{map[string]any{"product_id": it["product_id"], "quantity": 2}}})
				}
			}
		}
	}

	// ---------- cash in / out ----------
	for i, e := range []struct {
		typ, cat string
		amt      float64
	}{{"expense", "Rent", 2500000}, {"expense", "Electricity", 450000}, {"income", "Capital injection", 5000000}, {"expense", "Salary", 3000000}} {
		c.do("POST", "/finance-entries", map[string]any{"entry_date": now.AddDate(0, 0, -25+i*6).Format("2006-01-02"), "type": e.typ, "category": e.cat, "amount": e.amt, "payment_method": "bank_transfer"})
	}

	// ---------- stock opname, branch, transfer ----------
	c.do("POST", "/stock-opnames", map[string]any{"opname_date": now.AddDate(0, 0, -3).Format("2006-01-02"), "performed_by_name": "Vina Pazary", "performed_by_role": "cashier",
		"items": []any{map[string]any{"product_id": productIDs[0], "physical_stock": 140}, map[string]any{"product_id": productIDs[12], "physical_stock": 90, "note": "6 bottles leaking"}}})
	if a.Cfg.BranchesEnabled {
		if b := id(c.do("POST", "/branches", map[string]any{"name": "Lestari Laguboti", "code": "LGB", "manager_name": "Sari", "phone": "+6281277770000", "address": "Laguboti, Toba"})); b != "" {
			c.do("POST", "/stock-transfers", map[string]any{"to_branch_id": b, "transfer_date": now.AddDate(0, 0, -2).Format("2006-01-02"),
				"items": []any{map[string]any{"product_id": productIDs[0], "quantity": 20}, map[string]any{"product_id": productIDs[11], "quantity": 24}}})
			c.do("POST", "/stock-transfers", map[string]any{"to_branch_id": b, "transfer_date": now.Format("2006-01-02"), "requires_confirmation": true,
				"items": []any{map[string]any{"product_id": productIDs[8], "quantity": 10}}})
		}
	}

	// ---------- notifications ----------
	if c.err == nil {
		_, c.err = a.DB.Exec(ctx, `INSERT INTO notifications (store_id, source, title, message, link_route) VALUES ($1,'back_office','Welcome to Lestari','Your demo store is ready. Explore the reports!','dashboard')`, info.StoreID)
	}
	return info, c.err
}

// countCash splits an amount into notes and coins, largest first.
func countCash(amount int64) []any {
	var response []any
	for _, value := range models.Denominations {
		if quantity := amount / value; quantity > 0 {
			response = append(response, map[string]any{"value": value, "quantity": quantity})
			amount -= quantity * value
		}
	}
	return response
}
