package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type FinanceEntryService interface {
	FindFinanceEntries(
		ctx context.Context,
		request *models.FinanceEntryFilter,
	) ([]*models.FinanceEntry, int64, error)
	FindFinanceEntry(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FinanceEntryFilter,
	) (*models.FinanceEntry, error)
	CreateFinanceEntry(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FinanceEntry,
	) (*models.FinanceEntry, error)
	UpdateFinanceEntry(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FinanceEntry,
	) (*models.FinanceEntry, error)
	DeleteFinanceEntries(
		ctx context.Context,
		tx pgx.Tx,
		request *models.FinanceEntryFilter,
		deletion *models.Deletion,
	) error
}

type financeEntryService struct {
	financeEntryRepository repositories.FinanceEntryRepository
}

func NewFinanceEntryService(
	financeEntryRepository repositories.FinanceEntryRepository,
) FinanceEntryService {
	return &financeEntryService{
		financeEntryRepository: financeEntryRepository,
	}
}

func (q *financeEntryService) FindFinanceEntries(
	ctx context.Context,
	request *models.FinanceEntryFilter,
) ([]*models.FinanceEntry, int64, error) {
	response, total, err := q.financeEntryRepository.FindFinanceEntries(ctx, request)
	return response, total, err
}

func (q *financeEntryService) FindFinanceEntry(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FinanceEntryFilter,
) (*models.FinanceEntry, error) {
	response, err := q.financeEntryRepository.FindFinanceEntry(ctx, tx, request)
	return response, err
}

// checkReferences makes sure every related row belongs to the same branch.
func (q *financeEntryService) checkReferences(ctx context.Context, tx pgx.Tx, request *models.FinanceEntry) error {
	v := &helper.Validation{}
	if request.CashDrawerID != nil {
		exists, err := repositories.ReferenceExists(ctx, tx, "cash_drawers", "branch_id", *request.CashDrawerID, request.BranchID)
		if err != nil {
			return err
		}
		if !exists {
			v.Add("cash_drawer_id", "Not found.")
		}
	}
	return v.Err()
}

// checkShift refuses to change an expense of a shift: that would change the expected cash of the shift.
func (q *financeEntryService) checkShift(ctx context.Context, tx pgx.Tx, request *models.FinanceEntryFilter) error {
	financeEntry, err := q.FindFinanceEntry(ctx, tx, request)
	if err == nil && financeEntry.ShiftID != nil {
		err = models.ErrFinanceEntryOfShift
	}
	return err
}

func (q *financeEntryService) CreateFinanceEntry(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FinanceEntry,
) (*models.FinanceEntry, error) {
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	response, err := q.financeEntryRepository.CreateFinanceEntry(ctx, tx, request)
	return response, err
}

func (q *financeEntryService) UpdateFinanceEntry(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FinanceEntry,
) (*models.FinanceEntry, error) {
	if err := q.checkReferences(ctx, tx, request); err != nil {
		return nil, err
	}
	if request.ShiftID != nil {
		return nil, models.ErrFinanceEntryOfShift
	}
	response, err := q.financeEntryRepository.UpdateFinanceEntry(ctx, tx, request)
	return response, err
}

// DeleteFinanceEntries deletes every entry of the filter or none: a missing id is ErrFinanceEntryNotFound.
func (q *financeEntryService) DeleteFinanceEntries(
	ctx context.Context,
	tx pgx.Tx,
	request *models.FinanceEntryFilter,
	deletion *models.Deletion,
) error {
	if err := q.checkShift(ctx, tx, request); err != nil {
		return err
	}
	deleted, err := q.financeEntryRepository.DeleteFinanceEntries(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.FinanceEntryIDs)) {
		return models.ErrFinanceEntryNotFound
	}
	return nil
}
