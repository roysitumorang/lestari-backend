package models

import (
	"errors"
	"time"
	"uuid"
)

var (
	ErrStaffNotFound = errors.New("staff member not found")

	// StaffRoles are the roles a staff member can have; the owner is not staff.
	StaffRoles = []string{RoleCashier}

	// MapStaffSortings lists the fields a client may sort by (?sort=).
	MapStaffSortings = map[string]struct{}{
		"id":            {},
		"created_at":    {},
		"updated_at":    {},
		"name":          {},
		"email":         {},
		"phone":         {},
		"role":          {},
		"branch_id":     {},
		"address":       {},
		"status":        {},
		"last_login_at": {},
		"branch.name":   {},
	}
)

// Staff is a user of the store other than the owner.
type Staff struct {
	ID          uuid.UUID  `json:"id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6a"`
	StoreID     uuid.UUID  `json:"-"`
	Name        string     `json:"name" example:"Vina Pazary"`
	Email       string     `json:"email" example:"kasir@lestari.id"`
	Phone       *string    `json:"phone" example:"+6281299990001"`
	Role        string     `json:"role" example:"cashier" enums:"cashier"`
	BranchID    *uuid.UUID `json:"branch_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	Branch      *Reference `json:"branch"`
	Address     *string    `json:"address" example:"Balige"`
	Status      string     `json:"status" example:"invited" enums:"invited,active,disabled"`
	LastLoginAt *time.Time `json:"last_login_at" example:"2026-11-08T08:02:00+07:00"`
	CreatedAt   time.Time  `json:"created_at" example:"2026-11-08T10:32:00+07:00"`
	UpdatedAt   time.Time  `json:"updated_at" example:"2026-11-08T10:32:00+07:00"`
	// Password is a new secret to store (hashed by the service); empty means unchanged.
	Password string `json:"-" db:"-"`
}

// StaffRequest is the body of POST /staff and PUT /staff/{id}. On update only the attributes present are changed.
type StaffRequest struct {
	Nulls `json:"-"`
	Name  *string `json:"name" example:"Vina Pazary"`
	Email *string `json:"email" example:"kasir@lestari.id"`
	// base64 of the password; required on create
	Password *string `json:"password" example:"a2FzaXIxMjM0NQ=="`
	Phone    *string `json:"phone" example:"+6281299990001"`
	Role     *string `json:"role" example:"cashier" enums:"cashier"`
	// the active branch when left out on create
	BranchID *uuid.UUID `json:"branch_id" example:"019a5f3c-8b2e-7d41-9c3a-5e8f1b2c4d6b"`
	Address  *string    `json:"address" example:"Balige"`
}

// Apply copies the attributes present in the request onto the staff member.
func (q *StaffRequest) Apply(staff *Staff) *Staff {
	if q.Name != nil {
		staff.Name = *q.Name
	}
	if q.Email != nil {
		staff.Email = *q.Email
	}
	if q.Password != nil {
		staff.Password = *q.Password
	}
	if q.Phone != nil || q.IsNull("phone") {
		staff.Phone = q.Phone
	}
	if q.Role != nil {
		staff.Role = *q.Role
	}
	if q.BranchID != nil || q.IsNull("branch_id") {
		staff.BranchID = q.BranchID
	}
	if q.Address != nil || q.IsNull("address") {
		staff.Address = q.Address
	}
	return staff
}

// StaffFilter selects staff members that are not deleted; build it with NewStaffFilter().With…().
type StaffFilter struct {
	StaffIDs,
	StoreIDs []uuid.UUID
	Role,
	Status *string
	BranchID *uuid.UUID
	Keyword  string
	Sortings []Sorting
	Limit,
	Page int64
}

func NewStaffFilter() *StaffFilter {
	return &StaffFilter{}
}

func (q *StaffFilter) WithStaffIDs(staffIDs ...uuid.UUID) *StaffFilter {
	q.StaffIDs = staffIDs
	return q
}

func (q *StaffFilter) WithStoreIDs(storeIDs ...uuid.UUID) *StaffFilter {
	q.StoreIDs = storeIDs
	return q
}

func (q *StaffFilter) WithRole(role string) *StaffFilter {
	q.Role = &role
	return q
}

func (q *StaffFilter) WithStatus(status string) *StaffFilter {
	q.Status = &status
	return q
}

func (q *StaffFilter) WithBranchID(branchID uuid.UUID) *StaffFilter {
	q.BranchID = &branchID
	return q
}

func (q *StaffFilter) WithKeyword(keyword string) *StaffFilter {
	q.Keyword = keyword
	return q
}

func (q *StaffFilter) WithSortings(sortings ...Sorting) *StaffFilter {
	q.Sortings = sortings
	return q
}

func (q *StaffFilter) WithLimit(limit int64) *StaffFilter {
	q.Limit = limit
	return q
}

// WithPage sets the 1-based page.
func (q *StaffFilter) WithPage(page int64) *StaffFilter {
	q.Page = page
	return q
}

// SentResponse is the data of the endpoints that send a message.
type SentResponse struct {
	Sent bool `json:"sent" example:"true"`
}
