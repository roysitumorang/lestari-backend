package router

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/goccy/go-json"
)

// auditEntry is what the activity log says about one record.
type auditEntry struct {
	action, reason, description, user string
	changes                           map[string][2]any
}

func (h *harness) auditOf(id string) (response []auditEntry) {
	h.t.Helper()
	rows, err := h.a.DB.Query(context.Background(), `SELECT t.action, COALESCE(t.reason, ''), t.description, u.email, t.changes
	FROM activity_logs t
	JOIN users u ON u.id = t.created_by
	WHERE t.entity_id = $1
	ORDER BY t.id`, id)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry auditEntry
		var changes json.RawMessage
		if err = rows.Scan(&entry.action, &entry.reason, &entry.description, &entry.user, &changes); err != nil {
			h.t.Fatal(err)
		}
		if err = json.Unmarshal(changes, &entry.changes); err != nil {
			h.t.Fatal(err)
		}
		response = append(response, entry)
	}
	return
}

func (h *harness) row(query string, args []any, into ...any) {
	h.t.Helper()
	if err := h.a.DB.QueryRow(context.Background(), query, args...).Scan(into...); err != nil {
		h.t.Fatal(err)
	}
}

func TestAuditOfProducts(t *testing.T) {
	h := setup(t)
	category := dataOf(h.json("POST", "/categories", map[string]any{"name": "Audited"}, 201))["id"].(string)
	id := dataOf(h.json("POST", "/products", map[string]any{"name": "Audited", "selling_price": 15000, "purchase_price": 9000, "stock": 5, "category_id": category}, 201))["id"].(string)
	h.json("PUT", "/products/"+id, map[string]any{"selling_price": 16500, "unit": "pcs", "name": "Audited"}, 200)
	var before, after string
	h.row("SELECT updated_at::text FROM products WHERE id = $1", []any{id}, &before)
	h.json("PUT", "/products/"+id, map[string]any{"selling_price": 16500}, 200) // nothing changed
	h.row("SELECT updated_at::text FROM products WHERE id = $1", []any{id}, &after)
	log := h.auditOf(id)
	if len(log) != 2 || before != after {
		t.Fatalf("%d entries, updated_at %s and %s: %+v", len(log), before, after, log)
	}
	if log[0].action != "products_created" || log[0].changes["selling_price"] != [2]any{nil, 15000.0} || log[0].changes["category"] != [2]any{nil, "Audited"} {
		t.Errorf("created: %+v", log[0])
	}
	if log[1].action != "products_updated" || len(log[1].changes) != 2 || log[1].changes["selling_price"] != [2]any{15000.0, 16500.0} || log[1].changes["unit"] != [2]any{nil, "pcs"} || log[1].user != "demo@lestari.id" {
		t.Errorf("updated: %+v", log[1])
	}
	// a deletion needs a reason
	h.json("DELETE", "/products/"+id, nil, 422)
	h.json("DELETE", "/products/"+id, map[string]any{"deletion_reason": "  "}, 422)
	h.json("DELETE", "/products/"+id, map[string]any{"deletion_reason": "Entered twice"}, 204)
	h.json("GET", "/products/"+id, nil, 404)
	h.json("DELETE", "/products/"+id, why, 404)
	var by, reason string
	var isSet bool
	h.row("SELECT u.email, t.deletion_reason, t.deleted_at IS NOT NULL FROM products t JOIN users u ON u.id = t.deleted_by WHERE t.id = $1", []any{id}, &by, &reason, &isSet)
	if by != "demo@lestari.id" || reason != "Entered twice" || !isSet {
		t.Error(by, reason, isSet)
	}
	if log = h.auditOf(id); len(log) != 3 || log[2].action != "products_deleted" || log[2].reason != "Entered twice" {
		t.Errorf("deleted: %+v", log)
	}
	// it is on the page of the owner, in their language
	page := rows(h.json("GET", "/account/activity-logs", nil, 200))
	if first := page[0].(map[string]any); first["reason"] != "Entered twice" || !strings.Contains(first["description"].(string), "Audited") {
		t.Errorf("%v", first)
	}
}

func TestDeletedCategoryLeavesItsProducts(t *testing.T) {
	h := setup(t)
	category := dataOf(h.json("POST", "/categories", map[string]any{"name": "Leaving"}, 201))["id"].(string)
	id := dataOf(h.json("POST", "/products", map[string]any{"name": "Left", "selling_price": 1, "category_id": category}, 201))["id"].(string)
	h.json("DELETE", "/categories/"+category, why, 204)
	if product := dataOf(h.json("GET", "/products/"+id, nil, 200)); product["category_id"] != nil {
		t.Error(product["category_id"])
	}
	for _, item := range rows(h.json("GET", "/categories?per_page=1000", nil, 200)) {
		if item.(map[string]any)["id"] == category {
			t.Error("a deleted category is still listed")
		}
	}
}

// Two people who edit different attributes at the same time both keep their change.
func TestEditsAtTheSameTime(t *testing.T) {
	h := setup(t)
	for range 8 {
		id := dataOf(h.json("POST", "/products", map[string]any{"name": "Shared", "selling_price": 1000, "purchase_price": 500}, 201))["id"].(string)
		var wait sync.WaitGroup
		for _, body := range []map[string]any{{"selling_price": 2000}, {"purchase_price": 700}, {"unit": "box"}} {
			wait.Go(func() { h.call("PUT", "/products/"+id, body) })
		}
		wait.Wait()
		product := dataOf(h.json("GET", "/products/"+id, nil, 200))
		if product["selling_price"] != 2000.0 || product["purchase_price"] != 700.0 || product["unit"] != "box" {
			t.Fatal(product["selling_price"], product["purchase_price"], product["unit"])
		}
	}
}

func TestDeletedSale(t *testing.T) {
	h := setup(t)
	pid := dataOf(h.json("POST", "/products", map[string]any{"name": "Returned", "selling_price": 1000, "stock": 10}, 201))["id"].(string)
	sale := dataOf(h.json("POST", "/sales", map[string]any{"payment_method": "cash", "items": []any{map[string]any{"product_id": pid, "quantity": 4}}}, 201))
	id := sale["id"].(string)
	if sale["cashier_name"] != "Abigael Lestari" || sale["sold_at"] == nil {
		t.Error(sale["cashier_name"], sale["sold_at"])
	}
	h.json("POST", "/sales/"+id+"/returns", map[string]any{"items": []any{map[string]any{"product_id": pid, "quantity": 1}}, "reason": "Damaged"}, 201)
	revenue := func() string { return fmt.Sprint(dataOf(h.json("GET", "/dashboard", nil, 200))["summary"]) }
	before := revenue()
	h.json("DELETE", "/sales/"+id, map[string]any{"deletion_reason": "Wrong customer"}, 204)
	h.json("GET", "/sales/"+id, nil, 404)
	// one came back before: only three are given back now
	if stock := dataOf(h.json("GET", "/products/"+pid, nil, 200))["stock"]; stock != 10.0 {
		t.Errorf("stock %v, want 10", stock)
	}
	if now := revenue(); now == before {
		t.Errorf("the dashboard still counts the deleted sale: %v", now)
	}
	if log := h.auditOf(id); len(log) != 2 || log[1].reason != "Wrong customer" || log[1].description == "" {
		t.Errorf("%+v", log)
	}
}

func TestNoSecretsInTheLog(t *testing.T) {
	h := setup(t)
	id := dataOf(h.json("POST", "/staff", map[string]any{"name": "Secret", "email": "secret@lestari.id", "password": "cmFoYXNpYTEyMw==", "role": "cashier"}, 201))["id"].(string)
	h.json("PUT", "/staff/"+id, map[string]any{"password": "cmFoYXNpYTEyNA==", "phone": "+628111"}, 200)
	log := h.auditOf(id)
	if len(log) != 2 || log[1].changes["password"] == [2]any{} || len(log[1].changes) != 2 {
		t.Fatalf("%+v", log)
	}
	var leaks int
	h.row("SELECT COUNT(1) FROM activity_logs WHERE changes::text ~ '(password_hash|two_factor_secret|recovery_codes|\\$2[aby]\\$)'", nil, &leaks)
	if leaks > 0 {
		t.Error(leaks, "entries hold a secret")
	}
}

// Every table of the shop says who wrote a row, and refuses a deletion without a reason.
func TestAuditColumns(t *testing.T) {
	h := setup(t)
	system := []string{"activity_logs", "cities", "deactivation_requests", "jobs", "migrations", "notifications", "otp_codes", "provinces", "refresh_tokens", "stock_movements", "uploads",
		"return_items", "sale_fees", "sale_items", "stock_opname_items", "stock_transfer_items"}
	var missing string
	h.row(`SELECT COALESCE(STRING_AGG(t.table_name || '.' || c.name, ', '), '')
	FROM information_schema.tables t
	CROSS JOIN (VALUES ('created_by', 'NO'), ('created_at', 'NO'), ('updated_by', 'NO'), ('updated_at', 'NO'), ('deleted_by', 'YES'), ('deleted_at', 'YES'), ('deletion_reason', 'YES')) c (name, nullable)
	WHERE t.table_schema = 'public'
		AND t.table_type = 'BASE TABLE'
		AND t.table_name <> ALL($1)
		AND NOT EXISTS(
			SELECT 1
			FROM information_schema.columns i
			WHERE i.table_schema = 'public'
				AND i.table_name = t.table_name
				AND i.column_name = c.name
				AND i.is_nullable = c.nullable
				AND i.column_default IS NULL
		)`, []any{system}, &missing)
	if missing != "" {
		t.Error("missing: " + missing)
	}
	for _, statement := range []string{
		"UPDATE categories SET deleted_at = now()",
		"UPDATE categories SET deleted_at = now(), deleted_by = created_by, deletion_reason = ' '",
		"DELETE FROM users",
	} {
		if _, err := h.a.DB.Exec(context.Background(), statement); err == nil {
			t.Error("the database accepted: " + statement)
		}
	}
}
