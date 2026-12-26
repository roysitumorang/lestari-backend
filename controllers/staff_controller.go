package controllers

import (
	"errors"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/sanitizers"
	"github.com/roysitumorang/lestari-backend/services"
)

type staffController struct {
	authService     *middlewares.Service
	staffService    services.StaffService
	activityService services.ActivityService
}

func NewStaffController(
	authService *middlewares.Service,
	staffService services.StaffService,
	activityService services.ActivityService,
) *staffController {
	return &staffController{
		authService:     authService,
		staffService:    staffService,
		activityService: activityService,
	}
}

// Mount registers the routes of /staff.
func (q *staffController) Mount(r fiber.Router) {
	private := r.Group("", q.authService.Middleware())
	staff := private.Group("/staff")
	staff.Get("", q.V1Index)
	staff.Post("", q.V1Create)
	staff.Post("/bulk-delete", q.V1BulkDelete)
	staff.Get("/:id<guid>", q.V1Show)
	staff.Put("/:id<guid>", q.V1Update)
	staff.Delete("/:id<guid>", q.V1Delete)
	staff.Post("/:id<guid>/resend-invitation", q.V1ResendInvitation)
	staff.Get("/:id<guid>/activity-logs", q.V1Activity)
}

// staffError turns the staff errors into responses; anything else goes to the error handler as it is.
func staffError(err error) error {
	switch {
	case errors.Is(err, models.ErrStaffNotFound):
		return helper.NotFound("Staff member")
	}
	return writeError(err)
}

// oneStaff selects a staff member of the signed-in user's store by the id of the path.
func oneStaff(c fiber.Ctx, ctxt string) (uuid.UUID, *models.StaffFilter, error) {
	staffID, err := sanitizers.ParamID(c, "id", "Staff member")
	if err != nil {
		helper.Log(c.Context(), slog.LevelError, err.Error(), ctxt, "ErrParamID")
		return staffID, nil, err
	}
	return staffID, models.NewStaffFilter().WithStoreIDs(currentStoreID(c)).WithStaffIDs(staffID), nil
}

// V1Index godoc
//
//	@Summary		List staff
//	@Description	The users of the store other than the owner.
//	@Tags			Staff
//	@Param			q			query		string	false	"search in name, email, phone"
//	@Param			role		query		string	false	"only rows with this role"	Enums(cashier)
//	@Param			branch_id	query		string	false	"only staff of this branch (UUID)"
//	@Param			status		query		string	false	"only rows with this status"	Enums(invited, active, disabled)
//	@Param			sort		query		string	false	"sort field"					Enums(name, email, phone, role, branch_id, address, status, last_login_at, branch.name, created_at, updated_at)
//	@Param			order		query		string	false	"sort direction"				Enums(asc, desc)	default(asc)
//	@Param			page		query		int		false	"page, from 1"					default(1)
//	@Param			per_page	query		int		false	"rows per page"					default(25)	maximum(1000)
//	@Success		200			{object}	helper.Response{data=helper.Pagination{rows=[]models.Staff}}
//	@Failure		401			{object}	helper.Response{data=helper.ErrorData}
//	@Router			/staff [get]
func (q *staffController) V1Index(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "StaffController-V1Index"
	request := sanitizers.FindStaffs(c).WithStoreIDs(currentStoreID(c))
	response, total, err := q.staffService.FindStaffs(ctx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindStaffs")
		return err
	}
	return helper.List(c, response, page(request.Limit, request.Page, total))
}

// V1Show godoc
//
//	@Summary	Get one staff member
//	@Tags		Staff
//	@Param		id	path		string	true	"staff id (UUID)"
//	@Success	200	{object}	helper.Response{data=models.Staff}
//	@Failure	401	{object}	helper.Response{data=helper.ErrorData}
//	@Failure	404	{object}	helper.Response{data=helper.ErrorData}
//	@Router		/staff/{id} [get]
func (q *staffController) V1Show(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "StaffController-V1Show"
	_, filter, err := oneStaff(c, ctxt)
	if err != nil {
		return err
	}
	response, err := q.staffService.FindStaff(ctx, nil, filter)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindStaff")
		return staffError(err)
	}
	return helper.OK(c, response)
}

// V1Create godoc
//
//	@Summary		Create a staff member
//	@Description	Adds a cashier. The account starts as invited, in the active branch unless another is named. The password travels base64-encoded.
//	@Tags			Staff
//	@Param			request	body		models.StaffRequest	true	"staff member"
//	@Success		201		{object}	helper.Response{data=models.Staff}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		403		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/staff [post]
func (q *staffController) V1Create(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "StaffController-V1Create"
	request, err := sanitizers.ValidateStaff(c, true)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrValidateStaff")
		return err
	}
	now := time.Now()
	staff := request.Apply(&models.Staff{StoreID: currentStoreID(c), Status: models.UserStatusInvited, CreatedAt: now, UpdatedAt: now})
	if staff.BranchID == nil {
		staff.BranchID = new(currentBranchID(c))
	}
	var response *models.Staff
	if err = inTx(c, ctxt, func(tx pgx.Tx) (err error) {
		if response, err = q.staffService.CreateStaff(ctx, tx, staff); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateStaff")
		}
		return staffError(err)
	}); err != nil {
		return err
	}
	return helper.Created(c, response)
}

// V1Update godoc
//
//	@Summary		Update a staff member
//	@Description	Only the attributes present in the body are changed.
//	@Tags			Staff
//	@Param			id		path		string				true	"staff id (UUID)"
//	@Param			request	body		models.StaffRequest	true	"attributes to change"
//	@Success		200		{object}	helper.Response{data=models.Staff}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		403		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		404		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/staff/{id} [put]
func (q *staffController) V1Update(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "StaffController-V1Update"
	_, filter, err := oneStaff(c, ctxt)
	if err != nil {
		return err
	}
	request, err := sanitizers.ValidateStaff(c, false)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrValidateStaff")
		return err
	}
	staff, err := q.staffService.FindStaff(ctx, nil, filter)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindStaff")
		return staffError(err)
	}
	var response *models.Staff
	if err = inTx(c, ctxt, func(tx pgx.Tx) (err error) {
		request.Apply(staff).UpdatedAt = time.Now()
		if response, err = q.staffService.UpdateStaff(ctx, tx, staff); err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUpdateStaff")
		}
		return staffError(err)
	}); err != nil {
		return err
	}
	return helper.OK(c, response)
}

// deleteStaffs deletes staff members after the checks both delete endpoints share.
func (q *staffController) deleteStaffs(c fiber.Ctx, ctxt string, staffIDs []uuid.UUID) error {
	ctx := c.Context()
	if slices.Contains(staffIDs, currentUserID(c)) {
		err := helper.Conflict("You cannot delete your own account.")
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrOwnAccount")
		return err
	}
	return inTx(c, ctxt, func(tx pgx.Tx) error {
		err := q.staffService.DeleteStaffs(ctx, tx, currentStoreID(c), staffIDs, time.Now())
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDeleteStaffs")
		}
		return staffError(err)
	})
}

// V1Delete godoc
//
//	@Summary		Delete a staff member
//	@Description	Not your own account. The sessions of the staff member end.
//	@Tags			Staff
//	@Param			id	path	string	true	"staff id (UUID)"
//	@Success		204
//	@Failure		401	{object}	helper.Response{data=helper.ErrorData}
//	@Failure		403	{object}	helper.Response{data=helper.ErrorData}
//	@Failure		404	{object}	helper.Response{data=helper.ErrorData}
//	@Failure		409	{object}	helper.Response{data=helper.ErrorData}
//	@Router			/staff/{id} [delete]
func (q *staffController) V1Delete(c fiber.Ctx) error {
	ctxt := "StaffController-V1Delete"
	staffID, _, err := oneStaff(c, ctxt)
	if err != nil {
		return err
	}
	if err = q.deleteStaffs(c, ctxt, []uuid.UUID{staffID}); err != nil {
		return err
	}
	return helper.NoContent(c)
}

// V1BulkDelete godoc
//
//	@Summary		Delete several staff members
//	@Description	All or nothing: an unknown id (404) deletes none.
//	@Tags			Staff
//	@Param			request	body		models.BulkDeleteRequest	true	"ids to delete"
//	@Success		200		{object}	helper.Response{data=models.DeletedResponse}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		403		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		404		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		409		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/staff/bulk-delete [post]
func (q *staffController) V1BulkDelete(c fiber.Ctx) error {
	ctxt := "StaffController-V1BulkDelete"
	staffIDs, err := sanitizers.BulkDeleteIDs(c)
	if err != nil {
		helper.Log(c.Context(), slog.LevelError, err.Error(), ctxt, "ErrBulkDeleteIDs")
		return err
	}
	if err = q.deleteStaffs(c, ctxt, staffIDs); err != nil {
		return err
	}
	return helper.OK(c, models.DeletedResponse{Deleted: len(staffIDs)})
}

// V1ResendInvitation godoc
//
//	@Summary	Send the invitation again
//	@Tags		Staff
//	@Param		id	path		string	true	"staff id (UUID)"
//	@Success	200	{object}	helper.Response{data=models.SentResponse}
//	@Failure	401	{object}	helper.Response{data=helper.ErrorData}
//	@Failure	404	{object}	helper.Response{data=helper.ErrorData}
//	@Failure	409	{object}	helper.Response{data=helper.ErrorData}
//	@Router		/staff/{id}/resend-invitation [post]
func (q *staffController) V1ResendInvitation(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "StaffController-V1ResendInvitation"
	staffID, _, err := oneStaff(c, ctxt)
	if err != nil {
		return err
	}
	if err = q.staffService.ResendInvitation(ctx, currentStoreID(c), staffID, helper.T(c, "Your invitation to Lestari"), func(name string) string {
		return helper.T(c, "Hi {name}, you have been invited to Lestari. Sign in with this email address and the password your manager gave you.", "name", name)
	}); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrResendInvitation")
		return staffError(err)
	}
	return helper.OK(c, models.SentResponse{Sent: true})
}

// V1Activity godoc
//
//	@Summary	List the activity of a staff member
//	@Tags		Staff
//	@Param		id			path		string	true	"staff id (UUID)"
//	@Param		page		query		int		false	"page, from 1"	default(1)
//	@Param		per_page	query		int		false	"rows per page"	default(50)	maximum(1000)
//	@Success	200			{object}	helper.Response{data=helper.Pagination{rows=[]models.Activity}}
//	@Failure	401			{object}	helper.Response{data=helper.ErrorData}
//	@Router		/staff/{id}/activity-logs [get]
func (q *staffController) V1Activity(c fiber.Ctx) error {
	ctxt := "StaffController-V1Activity"
	staffID, _, err := oneStaff(c, ctxt)
	if err != nil {
		return err
	}
	// the list is limited to the store, so the id of someone else's user finds nothing
	return listActivity(c, ctxt, q.activityService, &models.ActivityFilter{UserID: staffID})
}
