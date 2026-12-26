package router

import (
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/roysitumorang/lestari-backend/config"
)

// newID makes an id the way a phone does; the tests run once per id, so a counter is unique enough.
func newID() string {
	idCounter++
	return fmt.Sprintf("019b5a00-%04x-7000-8000-%012x", idCounter, time.Now().UnixNano()&0xffffffffffff)
}

var idCounter int

func dataOf(m map[string]any) map[string]any { d, _ := m["data"].(map[string]any); return d }

func number(m map[string]any, key string) float64 { f, _ := m[key].(float64); return f }

// upload sends records and returns the status and message of each, by id.
func (h *harness) upload(body map[string]any) (status, message map[string]string) {
	h.t.Helper()
	status, message = map[string]string{}, map[string]string{}
	results, _ := dataOf(h.json("POST", "/sync", body, 200))["results"].([]any)
	for _, item := range results {
		row := item.(map[string]any)
		id := row["id"].(string)
		status[id] = row["status"].(string)
		message[id], _ = row["message"].(string)
	}
	return
}

func (h *harness) signIn(email string) {
	h.t.Helper()
	var user, store string
	if err := h.a.DB.QueryRow(h.t.Context(), `SELECT id, store_id FROM users WHERE email = $1 AND deleted_at IS NULL`, email).Scan(&user, &store); err != nil {
		h.t.Fatal(err)
	}
	tokens, err := h.a.Auth.Issue(h.t.Context(), user, store, true)
	if err != nil {
		h.t.Fatal(err)
	}
	h.token = tokens.AccessToken
}

func TestIntegrationSync(t *testing.T) {
	h := setup(t)
	owner := h.token
	now := time.Now()
	stamp := func(minutes int) string {
		return now.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano)
	}
	p := dataOf(h.json("POST", "/products", map[string]any{"name": "Sync probe", "selling_price": 10000, "purchase_price": 6000, "stock": 5,
		"variants": []any{map[string]any{"name": "Large", "selling_price": 12000, "purchase_price": 7000}}}, 201))
	pid := p["id"].(string)
	stock := func() float64 {
		t.Helper()
		token := h.token
		h.token = owner
		defer func() { h.token = token }()
		return number(dataOf(h.json("GET", "/products/"+pid, nil, 200)), "stock")
	}

	// the cashier downloads everything once, without cost prices
	h.signIn("kasir@lestari.id")
	code, raw, _ := h.call("GET", "/sync", nil)
	if code != 200 || strings.Contains(string(raw), "purchase_price") {
		t.Fatalf("download: status %d, cost price included: %v", code, strings.Contains(string(raw), "purchase_price"))
	}
	full := dataOf(h.json("GET", "/sync", nil, 200))
	if full["is_full"] != true || len(full["products"].([]any)) < 17 || len(full["payment_methods"].([]any)) == 0 || len(full["cash_drawers"].([]any)) == 0 ||
		full["settings"].(map[string]any)["store"].(map[string]any)["name"] != "Apotik Lestari" {
		t.Fatalf("full download: %d products", len(full["products"].([]any)))
	}
	since := full["synced_at"].(string)

	// a whole shift recorded offline
	drawer := full["cash_drawers"].([]any)[0].(map[string]any)["id"]
	shift, entry, second, sale, ret := newID(), newID(), newID(), newID(), newID()
	opening := []any{map[string]any{"value": 50000, "quantity": 2}}
	ice := map[string]any{"id": entry, "created_at": stamp(-200), "amount": 15000, "description": "Ice"}
	phoneShift := func(expenses ...any) map[string]any {
		return map[string]any{"id": shift, "cash_drawer_id": drawer, "opened_at": stamp(-300), "opening_cash": 100000, "opening_denominations": opening, "expenses": expenses}
	}
	body := map[string]any{
		"shifts": []any{phoneShift(ice)},
		"sales": []any{map[string]any{"id": sale, "receipt_number": "S/OFF/A1-0001", "created_at": stamp(-250), "shift_id": shift, "payment_method": "cash",
			"items":          []any{map[string]any{"product_id": pid, "product_name": "Sync probe", "quantity": 3, "unit_price": 9500, "discount_amount": 500}},
			"discount_total": 1000, "fees": []any{map[string]any{"fee_name": "Bag", "amount": 500}}, "grand_total": 27500, "paid_amount": 30000}},
		"returns": []any{map[string]any{"id": ret, "sale_id": sale, "shift_id": shift, "created_at": stamp(-240), "reason": "damaged", "items": []any{map[string]any{"product_id": pid, "quantity": 1}}}},
	}
	status, message := h.upload(body)
	for _, id := range []string{shift, sale, ret} {
		if status[id] != "created" {
			t.Fatalf("first upload: %v %v", status, message)
		}
	}
	if got := stock(); got != 3 {
		t.Errorf("stock after selling 3 and taking 1 back: %v", got)
	}
	// the connection dropped before the answer: sending the same records again changes nothing
	status, _ = h.upload(body)
	for _, id := range []string{shift, sale, ret} {
		if status[id] != "duplicate" {
			t.Errorf("second upload of %s: %s", id, status[id])
		}
	}
	if got := stock(); got != 3 {
		t.Errorf("stock after sending twice: %v", got)
	}
	// the sale keeps the price the customer paid; a cashier does not see the profit
	stored := dataOf(h.json("GET", "/sales/"+sale, nil, 200))
	if number(stored, "grand_total") != 27500 || number(stored, "change_amount") != 2500 || stored["profit"] != nil || stored["receipt_number"] != "S/OFF/A1-0001" {
		t.Errorf("stored sale: %v", stored)
	}
	h.token = owner
	// 28000 of goods - 1000 discount - 3 × 6000 cost
	if got := number(dataOf(h.json("GET", "/sales/"+sale, nil, 200)), "profit"); got != 9000 {
		t.Errorf("profit seen by the owner: %v", got)
	}
	h.signIn("kasir@lestari.id")

	// before closing, the phone corrects an expense and adds one
	water := map[string]any{"id": second, "created_at": stamp(-100), "amount": 5000, "description": "Water"}
	ice["amount"] = 12000
	if status, message = h.upload(map[string]any{"shifts": []any{phoneShift(ice, water)}}); status[shift] != "created" {
		t.Errorf("changed expenses: %v %v", status, message)
	}
	if status, _ = h.upload(map[string]any{"shifts": []any{phoneShift(ice, water)}}); status[shift] != "duplicate" {
		t.Errorf("same expenses: %v", status)
	}
	closing := func(expected, actual float64, reason string, denominations ...any) map[string]any {
		s := phoneShift(ice, water)
		s["closed_at"], s["expected_cash"], s["actual_cash"], s["difference_reason"], s["closing_denominations"] = stamp(-10), expected, actual, reason, denominations
		return map[string]any{"shifts": []any{s}}
	}
	hundred, coin := map[string]any{"value": 100000, "quantity": 1}, map[string]any{"value": 500, "quantity": 2}
	if status, message = h.upload(closing(101000, 101000, "", hundred)); status[shift] != "failed" || !strings.Contains(message[shift], "100.000") {
		t.Errorf("notes that do not add up: %v %v", status, message)
	}
	if status, _ = h.upload(closing(101100, 101000, " ", hundred, coin)); status[shift] != "failed" {
		t.Errorf("a difference without a reason: %v", status)
	}
	if status, message = h.upload(closing(101100, 101000, "Wrong change", hundred, coin)); status[shift] != "created" {
		t.Errorf("closing: %v %v", status, message)
	}
	// closed: sending it again, even with other expenses, changes nothing
	if status, _ = h.upload(map[string]any{"shifts": []any{phoneShift()}}); status[shift] != "duplicate" {
		t.Errorf("after closing: %v", status)
	}
	h.token = owner
	report := dataOf(h.json("GET", "/reports/shifts/"+shift, nil, 200))
	refund := number(report, "cash_refunds")
	if number(report, "expense_total") != 17000 || refund <= 0 || number(report, "expected_cash") != 100000+27500-refund-17000 || number(report, "actual_cash") != 101000 ||
		report["difference_reason"] != "Wrong change" || len(report["expenses"].([]any)) != 2 || report["cashier_name"] == nil {
		t.Errorf("shift report: %v", report)
	}
	h.signIn("kasir@lestari.id")

	// a bad record says why and does not hold the good one back; an oversold sale is accepted
	oversold, wrong, unknown, future := newID(), newID(), newID(), newID()
	line := func(id string, q float64) []any {
		return []any{map[string]any{"product_id": id, "quantity": q, "unit_price": 10000}}
	}
	status, message = h.upload(map[string]any{"sales": []any{
		map[string]any{"id": wrong, "receipt_number": "S/OFF/A1-0002", "created_at": stamp(-5), "payment_method": "cash", "items": line(pid, 1), "grand_total": 5000, "paid_amount": 5000},
		map[string]any{"id": unknown, "receipt_number": "S/OFF/A1-0003", "created_at": stamp(-5), "payment_method": "cash", "items": line(newID(), 1), "grand_total": 10000, "paid_amount": 10000},
		map[string]any{"id": future, "receipt_number": "S/OFF/A1-0004", "created_at": stamp(60 * 24 * 40), "payment_method": "cash", "items": line(pid, 1), "grand_total": 10000, "paid_amount": 10000},
		map[string]any{"id": oversold, "receipt_number": "S/OFF/A1-0005", "created_at": stamp(-4), "payment_method": "qris", "items": line(pid, 7), "grand_total": 70000, "paid_amount": 70000},
	}})
	if status[wrong] != "failed" || message[wrong] == "" || status[unknown] != "failed" || status[future] != "failed" || status[oversold] != "created" {
		t.Fatalf("mixed upload: %v %v", status, message)
	}
	if got := stock(); got != -4 {
		t.Errorf("stock after overselling: %v", got)
	}
	note := first(h.json("GET", "/notifications", nil, 200))
	if note == nil || note["title"] != "Stock below zero" || !strings.Contains(fmt.Sprint(note["message"]), "Sync probe") {
		t.Errorf("notification: %v", note)
	}

	// the next download brings only what changed, although the sales happened before the last one
	h.token = owner
	other := dataOf(h.json("POST", "/products", map[string]any{"name": "Sync gone", "selling_price": 1000}, 201))["id"].(string)
	h.json("DELETE", "/products/"+other, nil, 204)
	h.signIn("kasir@lestari.id")
	// move the clock of the last download past the overlap
	later, err := time.Parse(time.RFC3339Nano, since)
	if err != nil {
		t.Fatal(err)
	}
	delta := dataOf(h.json("GET", "/sync?since="+url.QueryEscape(later.Add(5*time.Minute).Format(time.RFC3339Nano)), nil, 200))
	changed, _ := delta["products"].([]any)
	found := false
	for _, item := range changed {
		row := item.(map[string]any)
		if row["id"] == pid {
			found = true
			if number(row, "stock") != -4 {
				t.Errorf("downloaded stock: %v", row["stock"])
			}
		}
	}
	if delta["is_full"] != false || !found || len(changed) != 1 || !strings.Contains(fmt.Sprint(delta["deleted_product_ids"]), other) {
		t.Errorf("second download: full %v, %d products, deleted %v", delta["is_full"], len(changed), delta["deleted_product_ids"])
	}
	h.json("GET", "/sync?since=yesterday", nil, 422)
}

// TestIntegrationCashier checks every endpoint: a cashier reaches the selling part only.
func TestIntegrationCashier(t *testing.T) {
	h := setup(t)
	h.signIn("kasir@lestari.id")
	open := map[string]bool{"GET /sales": true, "GET /sync": true, "GET /cash-drawers": true, "GET /auth/me": true, "GET /account/profile": true, "GET /notifications": true,
		"GET /notifications/unread-count": true}
	for _, route := range h.routes {
		method, path, _ := strings.Cut(route, " ")
		if method != "GET" || strings.Contains(path, ":") {
			continue
		}
		code, body, _ := h.call("GET", path, nil)
		if want := map[bool]int{true: 200, false: 403}[open[route]]; code != want {
			t.Errorf("%s as a cashier → %d, want %d: %s", route, code, want, trim(body))
		}
	}
	h.json("POST", "/products", map[string]any{"name": "Nope", "selling_price": 1}, 403)
	h.json("PUT", "/settings/store", map[string]any{"name": "Nope"}, 403)
	h.json("GET", "/sales/export", nil, 403)
	h.json("GET", "/reports/profit-loss", nil, 403)
	for _, item := range rows(h.json("GET", "/sales", nil, 200)) {
		if item.(map[string]any)["profit"] != nil {
			t.Fatal("a cashier sees the profit of a sale")
		}
	}
	me := dataOf(h.json("GET", "/auth/me", nil, 200))
	if me["role"] != "cashier" || me["features"].(map[string]any)["branches"] != true {
		t.Errorf("me: %v", me)
	}
}

// TestIntegrationBranchPrices checks that branches share the product list and nothing else.
func TestIntegrationBranchPrices(t *testing.T) {
	h := setup(t)
	var target string
	for _, item := range rows(h.json("GET", "/branches", nil, 200)) {
		if row := item.(map[string]any); row["is_head_office"] == false {
			target = row["id"].(string)
		}
	}
	in := func(branch, method, path string, body any, want int) map[string]any {
		h.t.Helper()
		h.branch = branch
		defer func() { h.branch = "" }()
		return h.json(method, path, body, want)
	}
	p := dataOf(h.json("POST", "/products", map[string]any{"name": "Two branches", "selling_price": 10000, "purchase_price": 6000, "stock": 10}, 201))
	path := "/products/" + p["id"].(string)
	there := dataOf(in(target, "GET", path, nil, 200))
	if number(there, "stock") != 0 || number(there, "selling_price") != 10000 || there["sku"] != p["sku"] {
		t.Fatalf("a new product in the other branch: %v", there)
	}
	// the price is the branch's own, the name is shared
	in(target, "PUT", path, map[string]any{"selling_price": 12500, "name": "Two branches!"}, 200)
	here := dataOf(h.json("GET", path, nil, 200))
	if number(here, "selling_price") != 10000 || here["name"] != "Two branches!" {
		t.Errorf("head office after the branch changed its price: %v %v", here["selling_price"], here["name"])
	}
	item := func(q float64) []any { return []any{map[string]any{"product_id": p["id"], "quantity": q}} }
	in(target, "POST", "/sales", map[string]any{"items": item(1)}, 422) // no stock there yet
	in(target, "POST", "/purchases", map[string]any{"purchase_date": time.Now().Format("2006-01-02"), "items": []any{map[string]any{"product_id": p["id"], "quantity": 4, "unit_cost": 8000}}}, 201)
	sale := dataOf(in(target, "POST", "/sales", map[string]any{"items": item(1)}, 201))
	if number(sale, "grand_total") != 12500 || number(sale, "profit") != 4500 {
		t.Errorf("sale in the branch: total %v profit %v", sale["grand_total"], sale["profit"])
	}
	there, here = dataOf(in(target, "GET", path, nil, 200)), dataOf(h.json("GET", path, nil, 200))
	if number(there, "stock") != 3 || number(there, "purchase_price") != 8000 || number(here, "stock") != 10 || number(here, "purchase_price") != 6000 {
		t.Errorf("stock and cost must stay apart: there %v @ %v, here %v @ %v", there["stock"], there["purchase_price"], here["stock"], here["purchase_price"])
	}
	// a new branch starts with every product, without stock
	fresh := dataOf(h.json("POST", "/branches", map[string]any{"name": "Third"}, 201))["id"].(string)
	if row := dataOf(in(fresh, "GET", path, nil, 200)); number(row, "stock") != 0 || number(row, "selling_price") != 10000 {
		t.Errorf("product in a new branch: %v", row)
	}
	// categories are shared
	if a, b := len(rows(h.json("GET", "/categories", nil, 200))), len(rows(in(target, "GET", "/categories", nil, 200))); a == 0 || a != b {
		t.Errorf("categories: %d here, %d there", a, b)
	}
}

// TestBranchesSwitch checks that a single shop does not offer the endpoints for several branches.
func TestBranchesSwitch(t *testing.T) {
	list := func(enabled bool) (all, branch int) {
		cfg := config.Load()
		cfg.BranchesEnabled = enabled
		q := NewService(cfg, nil, nil, nil)
		for _, route := range q.Routes(q.NewApp(slog.New(slog.NewTextHandler(io.Discard, nil)))) {
			all++
			if strings.Contains(route, "branch") || strings.Contains(route, "transfer") {
				branch++
			}
		}
		return
	}
	allOn, branchOn := list(true)
	allOff, branchOff := list(false)
	if branchOff != 0 || branchOn < 20 || allOn-allOff != branchOn {
		t.Errorf("on: %d routes, %d about branches; off: %d and %d", allOn, branchOn, allOff, branchOff)
	}
}

// TestRegistrationSwitch checks that nobody can sign up a new store unless the server allows it.
func TestRegistrationSwitch(t *testing.T) {
	if config.Load().RegistrationEnabled {
		t.Error("sign-up is open by default")
	}
	for enabled, want := range map[bool]int{false: 403, true: 422} {
		cfg := config.Load()
		cfg.RegistrationEnabled = enabled
		app := NewService(cfg, nil, nil, nil).NewApp(slog.New(slog.NewTextHandler(io.Discard, nil)))
		request := httptest.NewRequest("POST", cfg.APIPrefix+"/auth/register", strings.NewReader("{}"))
		request.Header.Set("Content-Type", "application/json")
		response, err := app.Test(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != want {
			t.Errorf("enabled %v: status %d, want %d", enabled, response.StatusCode, want)
		}
	}
}
