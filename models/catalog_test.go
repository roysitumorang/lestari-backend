package models

import (
	"slices"
	"testing"

	"github.com/roysitumorang/lestari-backend/i18n"
)

// statusCodes are values the API stores and documents and messages print through the dictionary.
var statusCodes = []string{
	"pending", "paid", "unpaid", "partially_paid", "completed", "cancelled", "expired", "failed", "success",
	"accepted", "rejected", "received", "in_transit", "approved", "new", "payable", "receivable", "sale", "purchase",
}

// TestCodesTranslated checks that the codes printed on documents have a Bahasa Indonesia entry.
func TestCodesTranslated(t *testing.T) {
	for _, text := range slices.Concat(statusCodes, SalePaymentMethods) {
		if !i18n.Has(text) {
			t.Errorf("no Bahasa Indonesia entry for %q", text)
		}
	}
}
