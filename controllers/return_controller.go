package controllers

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/export"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/sanitizers"
	"github.com/roysitumorang/lestari-backend/services"
)

type returnController struct {
	authService   *middlewares.Service
	returnService services.ReturnService
}

func NewReturnController(
	authService *middlewares.Service,
	returnService services.ReturnService,
) *returnController {
	return &returnController{
		authService:   authService,
		returnService: returnService,
	}
}

// Mount registers the return routes: the list under /sales-returns, and the creation under the sale returned
// against.
func (q *returnController) Mount(r fiber.Router) {
	private := r.Group("", q.authService.Middleware())
	private.Get("/sales-returns", q.V1SalesReturns)
	private.Get("/sales-returns/export", q.V1SalesReturnsExport)
	private.Get("/sales-returns/:id<guid>", q.V1SalesReturn)
	private.Post("/sales/:id<guid>/returns", q.V1CreateSalesReturn)
}

// returnError turns the return errors into responses; anything else goes to the error handler as it is.
func returnError(err error) error {
	switch {
	case errors.Is(err, models.ErrReturnNotFound):
		return helper.NotFound("Sales return")
	case errors.Is(err, models.ErrSaleNotFound):
		return helper.NotFound("Sale")
	}
	return writeError(err)
}

var returnExportColumns = []export.Column{
	{Key: "id", Label: "id"},
	{Key: "return_number", Label: "return_number"},
	{Key: "created_at", Label: "created_at", Format: "datetime"},
	{Key: "refund_method", Label: "refund_method"},
	{Key: "refund_amount", Label: "refund_amount", Format: "number"},
	{Key: "reason", Label: "reason"},
	{Key: "cashier_name", Label: "cashier_name"},
	{Key: "item_count", Label: "item_count", Format: "number"},
	{Key: "sale_id", Label: "sale_id"},
	{Key: "receipt_number", Label: "receipt_number"},
}

// V1SalesReturns godoc
//
//	@Summary		List sales returns
//	@Description	Goods customers returned, newest first.
//	@Tags			Sales
//	@Param			q			query		string	false	"search in return number, sale number"
//	@Param			start_date	query		string	false	"returns on or after this date (YYYY-MM-DD)"
//	@Param			end_date	query		string	false	"returns on or before this date (YYYY-MM-DD)"
//	@Param			sort		query		string	false	"sort field"		Enums(created_at, return_number, refund_method, refund_amount, cashier_name, item_count)
//	@Param			order		query		string	false	"sort direction"	Enums(asc, desc)	default(asc)
//	@Param			page		query		int		false	"page, from 1"		default(1)
//	@Param			per_page	query		int		false	"rows per page"		default(25)	maximum(1000)
//	@Success		200			{object}	helper.Response{data=helper.Pagination{rows=[]models.Return}}
//	@Failure		401			{object}	helper.Response{data=helper.ErrorData}
//	@Router			/sales-returns [get]
func (q *returnController) V1SalesReturns(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "ReturnController-V1SalesReturns"
	request := sanitizers.FindReturns(c)
	request.BranchID = currentBranchID(c)
	response, total, err := q.returnService.FindReturns(ctx, request)
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrFindReturns")
		return err
	}
	return helper.List(c, response, page(request.Limit, request.Page, total))
}

// V1SalesReturnsExport godoc
//
//	@Summary		Export sales returns
//	@Description	The rows of the list (same filters and sorting, up to 50,000) as a file.
//	@Tags			Sales
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv,application/pdf
//	@Param			format		query		string	false	"file format"	Enums(xlsx, csv, pdf)	default(xlsx)
//	@Param			q			query		string	false	"search in return number, sale number"
//	@Param			start_date	query		string	false	"returns on or after this date (YYYY-MM-DD)"
//	@Param			end_date	query		string	false	"returns on or before this date (YYYY-MM-DD)"
//	@Success		200			{file}		binary
//	@Failure		401			{object}	helper.Response{data=helper.ErrorData}
//	@Router			/sales-returns/export [get]
func (q *returnController) V1SalesReturnsExport(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "ReturnController-V1SalesReturnsExport"
	request := sanitizers.FindReturns(c)
	request.BranchID, request.Limit, request.Page = currentBranchID(c), exportLimit, 1
	response, _, err := q.returnService.FindReturns(ctx, request)
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrFindReturns")
		return err
	}
	return writeExport(c, ctxt, "sales-returns", "Sales returns", returnExportColumns, response)
}

// V1SalesReturn godoc
//
//	@Summary	Show a sales return
//	@Tags		Sales
//	@Param		id	path		string	true	"return id (UUID)"
//	@Success	200	{object}	helper.Response{data=models.Return}
//	@Failure	401	{object}	helper.Response{data=helper.ErrorData}
//	@Failure	404	{object}	helper.Response{data=helper.ErrorData}
//	@Router		/sales-returns/{id} [get]
func (q *returnController) V1SalesReturn(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "ReturnController-V1SalesReturn"
	returnID, err := sanitizers.ParamID(c, "id", "Sales return")
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrParamID")
		return err
	}
	response, err := q.returnService.FindReturn(ctx, nil, currentBranchID(c), returnID)
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrFindReturn")
		return returnError(err)
	}
	return helper.OK(c, response)
}

// V1CreateSalesReturn godoc
//
//	@Summary		Return items of a sale
//	@Description	Used by cashier apps. Every item must be on the sale, for no more than was sold; its stock goes back (the ingredients for a recipe) and the refund is worked out from what was paid for it. The number (RJ/YYYYMMDD/NNNN) is generated.
//	@Tags			Sales
//	@Param			id		path		string					true	"sale id (UUID)"
//	@Param			request	body		models.ReturnRequest	true	"items to return"
//	@Success		201		{object}	helper.Response{data=models.Return}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		404		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/sales/{id}/returns [post]
func (q *returnController) V1CreateSalesReturn(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "ReturnController-V1CreateSalesReturn"
	saleID, err := sanitizers.ParamID(c, "id", "Sale")
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrParamID")
		return err
	}
	request, err := sanitizers.ValidateReturn(c)
	if err != nil {
		helper.LogError(ctx, err, ctxt, "ErrValidateReturn")
		return err
	}
	var response *models.Return
	if err = inTx(c, ctxt, func(tx pgx.Tx) (err error) {
		if response, err = q.returnService.CreateReturn(ctx, tx, &models.ReturnCreate{
			ReturnRequest: request,
			BranchID:      currentBranchID(c),
			SaleID:        saleID,
			Actor:         currentActor(c),
			At:            time.Now(),
		}); err != nil {
			helper.LogError(ctx, err, ctxt, "ErrCreateReturn")
		}
		return returnError(err)
	}); err != nil {
		return err
	}
	return helper.Created(c, response)
}
