package controllers

import (
	"errors"
	"log/slog"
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

type syncController struct {
	authService *middlewares.Service
	syncService services.SyncService
}

func NewSyncController(
	authService *middlewares.Service,
	syncService services.SyncService,
) *syncController {
	return &syncController{
		authService: authService,
		syncService: syncService,
	}
}

// Mount registers the routes of /sync.
func (q *syncController) Mount(r fiber.Router) {
	private := r.Group("", q.authService.Middleware())
	private.Get("", q.V1Download)
	private.Post("", q.V1Upload)
}

// V1Download godoc
//
//	@Summary		Download what the cashier app needs offline
//	@Description	Products with their prices and stock in the active branch, categories, taxes, discounts, sales fees, payment methods, cash drawers and settings. The first download, without since, holds every product; later ones only the products changed or deleted since then, while the short lists and the settings always come whole. Cost prices are never included. Upload first, then download, so the stock counts the sales of the phone.
//	@Tags			Sync
//	@Param			since	query		string	false	"synced_at of the last download (ISO 8601)"
//	@Success		200		{object}	helper.Response{data=models.SyncDownload}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/sync [get]
func (q *syncController) V1Download(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "SyncController-V1Download"
	since, err := sanitizers.SyncSince(c)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrSyncSince")
		return err
	}
	response, err := q.syncService.Download(ctx, currentStoreID(c), currentBranchID(c), since, time.Now())
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDownload")
		return err
	}
	return helper.OK(c, response)
}

// V1Upload godoc
//
//	@Summary		Upload what the cashier app recorded offline
//	@Description	Shifts, cash entries, sales and returns, at most 500 records at a time. Every record carries an id made on the phone (UUID v7), so sending it again answers "duplicate" and stores nothing. Each record is saved on its own: a failed one says why and does not stop the others. A sale is stored with the amounts of its receipt, which must add up, and is accepted even when the stock does not cover it; the store is then notified. A shift is sent when it opens and again when it closes.
//	@Tags			Sync
//	@Param			request	body		models.SyncUpload	true	"records of the phone"
//	@Success		200		{object}	helper.Response{data=models.SyncUploadResponse}
//	@Failure		400		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		401		{object}	helper.Response{data=helper.ErrorData}
//	@Failure		422		{object}	helper.Response{data=helper.ErrorData}
//	@Router			/sync [post]
func (q *syncController) V1Upload(c fiber.Ctx) error {
	ctx := c.Context()
	ctxt := "SyncController-V1Upload"
	request, err := sanitizers.ValidateSyncUpload(c)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrValidateSyncUpload")
		return err
	}
	sender := &models.SyncContext{StoreID: currentStoreID(c), BranchID: currentBranchID(c), Actor: currentActor(c), At: time.Now()}
	response := &models.SyncUploadResponse{Results: []*models.SyncResult{}}
	save := func(kind string, id uuid.UUID, fn func(tx pgx.Tx) (string, error)) {
		result := &models.SyncResult{Kind: kind, ID: id}
		err := inTx(c, ctxt, func(tx pgx.Tx) (err error) {
			result.Status, err = fn(tx)
			return err
		})
		if err != nil {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrSave")
			result.Status, result.Message = models.SyncStatusFailed, syncMessage(c, err)
			response.Failed++
		}
		response.Results = append(response.Results, result)
	}
	// shifts come first because sales refer to them, sales before returns for the same reason
	for _, item := range request.Shifts {
		if item != nil {
			save(models.SyncKindShift, item.ID, func(tx pgx.Tx) (string, error) { return q.syncService.SaveShift(ctx, tx, sender, item) })
		}
	}
	for _, item := range request.FinanceEntries {
		if item != nil {
			save(models.SyncKindFinanceEntry, item.ID, func(tx pgx.Tx) (string, error) { return q.syncService.SaveFinanceEntry(ctx, tx, sender, item) })
		}
	}
	for _, item := range request.Sales {
		if item != nil {
			save(models.SyncKindSale, item.ID, func(tx pgx.Tx) (string, error) { return q.syncService.SaveSale(ctx, tx, sender, item) })
		}
	}
	for _, item := range request.Returns {
		if item != nil {
			save(models.SyncKindReturn, item.ID, func(tx pgx.Tx) (string, error) { return q.syncService.SaveReturn(ctx, tx, sender, item) })
		}
	}
	return helper.OK(c, response)
}

// syncMessage explains to the cashier why a record was refused; what went wrong inside the server stays in its log.
func syncMessage(c fiber.Ctx, err error) string {
	known := &helper.Error{}
	if errors.As(err, &known) {
		return describeError(helper.Lang(c), known)
	}
	return helper.T(c, "The server could not save this record. Try again later.")
}
