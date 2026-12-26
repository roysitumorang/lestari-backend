package middlewares

import (
	"strings"

	"github.com/roysitumorang/lestari-backend/helper"
)

// cashierRoutes is everything a cashier may call, as "METHOD /path" with "*" for the id of a record and a final "/**"
// for the rest. Whatever is not listed belongs to the owner, so a new endpoint is closed to cashiers until it is
// added here.
var cashierRoutes = []string{
	"GET /auth/**",
	"POST /auth/**",
	"PUT /auth/**",
	"GET /account/profile",
	"PUT /account/profile",
	"POST /account/phone-verification/**",
	"POST /account/two-factor/**",
	"GET /notifications/**",
	"POST /notifications/**",
	"POST /uploads",
	"GET /sync",
	"POST /sync",
	"GET /cash-drawers",
	"GET /sales",
	"POST /sales",
	"GET /sales/*",
	"GET /sales/*/receipt",
	"POST /sales/*/returns",
	"POST /shifts",
	"POST /shifts/*/expenses",
	"DELETE /shifts/*/expenses/*",
	"POST /shifts/*/close",
}

// CashierMay tells whether a cashier may call an endpoint; path is without the API prefix.
func CashierMay(method, path string) bool {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for _, route := range cashierRoutes {
		allowed, pattern, _ := strings.Cut(route, " /")
		if allowed == method && matchRoute(strings.Split(pattern, "/"), segments) {
			return true
		}
	}
	return false
}

func matchRoute(pattern, segments []string) bool {
	for i, part := range pattern {
		if part == "**" {
			return true
		}
		if i >= len(segments) || part == "*" && !helper.IsUUID(segments[i]) || part != "*" && part != segments[i] {
			return false
		}
	}
	return len(pattern) == len(segments)
}
