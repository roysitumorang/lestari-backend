package sanitizers

import (
	"log/slog"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// FindStaffs reads the list query: q, role, branch_id, status, sort, order, page, per_page.
func FindStaffs(c fiber.Ctx) *models.StaffFilter {
	response := models.NewStaffFilter()
	if keyword := strings.TrimSpace(c.Query("q")); keyword != "" {
		response.WithKeyword(keyword)
	}
	if role := c.Query("role"); slices.Contains(models.StaffRoles, role) {
		response.WithRole(role)
	}
	if status := c.Query("status"); status != "" {
		response.WithStatus(status)
	}
	if branchID, ok := queryID(c, "branch_id"); ok {
		response.WithBranchID(branchID)
	}
	limit, page := paging(c)
	if sortBy, ok := sorting(c, models.MapStaffSortings); ok {
		response.WithSortings(sortBy)
	}
	return response.
		WithLimit(limit).
		WithPage(page)
}

// ValidateStaff reads a staff body. On create name, email, password and role are required (the role defaults to
// cashier); on update only what was sent is checked.
func ValidateStaff(c fiber.Ctx, create bool) (*models.StaffRequest, error) {
	ctxt := "StaffSanitizer-ValidateStaff"
	b, err := parseBody(c)
	if err != nil {
		helper.Log(c.Context(), slog.LevelError, err.Error(), ctxt, "ErrParseBody")
		return nil, err
	}
	v := &helper.Validation{}
	response := &models.StaffRequest{}
	response.Name = b.text(v, response, "name")
	response.Email = b.text(v, response, "email")
	response.Password = b.password(v, response, "password")
	response.Phone = b.text(v, response, "phone")
	response.Role = b.text(v, response, "role", models.StaffRoles...)
	response.BranchID = b.id(v, response, "branch_id")
	response.Address = b.text(v, response, "address")
	if response.Email != nil {
		*response.Email = strings.ToLower(*response.Email)
	}
	if response.Role == nil && create && len(v.Fields["role"]) == 0 {
		response.Role = new(models.RoleCashier)
	}
	required(v, "name", response.Name == nil && (create || response.IsNull("name")))
	required(v, "email", response.Email == nil && (create || response.IsNull("email")))
	required(v, "password", response.Password == nil && (create || response.IsNull("password")))
	required(v, "role", response.Role == nil && (create || response.IsNull("role")))
	return response, v.Err()
}
