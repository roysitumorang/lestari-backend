package sanitizers

import (
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// dateFilter reads ?start_date and ?end_date as optional filters.
func dateFilter(c fiber.Ctx) (startDate, endDate string) {
	startDate, _ = queryDate(c, "start_date")
	endDate, _ = queryDate(c, "end_date")
	return
}

// sortings reads ?sort and ?order against the fields a list may be sorted by.
func sortings(c fiber.Ctx, allowed map[string]struct{}) []models.Sorting {
	if item, ok := sorting(c, allowed); ok {
		return []models.Sorting{item}
	}
	return nil
}

// FindSales reads the list query of sales.
func FindSales(c fiber.Ctx) *models.SaleFilter {
	response := &models.SaleFilter{
		Keyword:       strings.TrimSpace(c.Query("q")),
		PaymentMethod: c.Query("payment_method"),
		Sortings:      sortings(c, models.MapSaleSortings),
	}
	response.CashierID, _ = QueryID(c, "cashier_id")
	response.StartDate, response.EndDate = dateFilter(c)
	response.Limit, response.Page = paging(c)
	return response
}

// ValidateSale reads the body of POST /sales. The second value is when the sale happened: created_at, or now.
func ValidateSale(c fiber.Ctx, now time.Time) (*models.SaleRequest, time.Time, error) {
	response, err := Decode[models.SaleRequest](c)
	if err != nil {
		return nil, now, err
	}
	v := &helper.Validation{}
	if len(response.Items) == 0 {
		v.Add("items", "Add at least one item.")
	}
	if response.PaymentMethod == "" {
		response.PaymentMethod = "cash"
	}
	if !slices.Contains(models.SalePaymentMethods, response.PaymentMethod) {
		v.Add("payment_method", "Choose a payment method.")
	}
	for i, item := range response.Items {
		if item == nil || item.Quantity <= 0 {
			v.Add("items", "Row {row}: quantity must be more than 0.", "row", i+1)
		}
	}
	if response.CreatedAt != "" {
		if now, err = time.Parse(time.RFC3339, response.CreatedAt); err != nil {
			v.Add("created_at", "Use an ISO 8601 date-time.")
		}
	}
	return response, now, v.Err()
}

// FindReturns reads the list query of sales returns.
func FindReturns(c fiber.Ctx) *models.ReturnFilter {
	response := &models.ReturnFilter{
		Keyword:  strings.TrimSpace(c.Query("q")),
		Sortings: sortings(c, models.MapReturnSortings),
	}
	response.StartDate, response.EndDate = dateFilter(c)
	response.Limit, response.Page = paging(c)
	return response
}

// ValidateReturn reads the body of a return, refunded in cash unless it says otherwise.
func ValidateReturn(c fiber.Ctx) (*models.ReturnRequest, error) {
	response, err := Decode[models.ReturnRequest](c)
	if err != nil {
		return nil, err
	}
	if response.RefundMethod == "" {
		response.RefundMethod = models.RefundMethodCash
	}
	return response, nil
}

// FindReport reads the parameters of a report: the period when the report has one (today by default), the
// filters and the page (50 rows by default).
func FindReport(c fiber.Ctx, dated bool) (*models.ReportFilter, error) {
	response := &models.ReportFilter{
		Keyword:       strings.TrimSpace(c.Query("q")),
		Type:          strings.TrimSpace(c.Query("type")),
		PaymentMethod: strings.TrimSpace(c.Query("payment_method")),
		Status:        strings.TrimSpace(c.Query("status")),
		Direction:     strings.TrimSpace(c.Query("direction")),
		Role:          strings.TrimSpace(c.Query("role")),
		GroupBy:       strings.TrimSpace(c.Query("group_by")),
	}
	response.CashierID, _ = QueryID(c, "cashier_id")
	response.CategoryID, _ = QueryID(c, "category_id")
	response.StaffID, _ = QueryID(c, "staff_id")
	response.CashDrawerID, _ = QueryID(c, "cash_drawer_id")
	response.Limit, response.Page = pageOf(c, 50)
	if !dated {
		return response, nil
	}
	var err error
	response.StartDate, response.EndDate, err = DateRange(c)
	return response, err
}

// FindDashboard reads ?date (today by default) of the dashboard.
func FindDashboard(c fiber.Ctx) (*models.DashboardFilter, error) {
	now := time.Now().In(helper.Location)
	day, err := time.ParseInLocation(time.DateOnly, c.Query("date", now.Format(time.DateOnly)), helper.Location)
	if err != nil {
		return nil, helper.Invalid("date", "Use the format YYYY-MM-DD.")
	}
	return &models.DashboardFilter{
		Date:         day.Format(time.DateOnly),
		PreviousDate: day.AddDate(0, 0, -1).Format(time.DateOnly),
	}, nil
}
