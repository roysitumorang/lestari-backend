package middlewares

import "testing"

func TestCashierMay(t *testing.T) {
	for _, route := range []string{
		"GET /sync", "POST /sync", "POST /sales", "GET /sales", "GET /sales/019b5a00-0000-7000-8000-000000000001/receipt", "POST /sales/019b5a00-0000-7000-8000-000000000001/returns", "GET /auth/me", "PUT /auth/password",
		"GET /notifications", "GET /notifications/unread-count", "POST /shifts/019b5a00-0000-7000-8000-000000000001/close", "POST /account/phone-verification",
	} {
		method, path := split(route)
		if !CashierMay(method, path) {
			t.Errorf("a cashier must be able to call %s", route)
		}
	}
	for _, route := range []string{
		"GET /reports/profit-loss", "GET /products", "POST /products", "DELETE /sales/019b5a00-0000-7000-8000-000000000001", "GET /sales/export", "GET /sales/019b5a00-0000-7000-8000-000000000001/delivery-note", "GET /dashboard", "GET /staff", "PUT /settings/store",
		"GET /settings/store", "POST /purchases", "GET /finance-entries", "POST /settings/reset-data", "GET /salesx", "GET /", "POST /stock-opnames/019b5a00-0000-7000-8000-000000000001/approve",
	} {
		method, path := split(route)
		if CashierMay(method, path) {
			t.Errorf("a cashier must not be able to call %s", route)
		}
	}
}

func split(route string) (method, path string) {
	for i := range route {
		if route[i] == ' ' {
			return route[:i], route[i+1:]
		}
	}
	return route, ""
}
