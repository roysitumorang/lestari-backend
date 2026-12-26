package services

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type BranchService interface {
	FindBranches(ctx context.Context, request *models.BranchFilter) ([]*models.Branch, int64, error)
	FindBranch(ctx context.Context, tx pgx.Tx, request *models.BranchFilter) (*models.Branch, error)
	// CreateBranch creates a branch with its payment methods, a cash drawer and every product of the
	// store at head-office prices, without stock.
	CreateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error)
	// UpdateBranch saves a branch.
	UpdateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error)
	// DeleteBranch deletes a branch with its users; the head office cannot be deleted.
	DeleteBranch(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, at time.Time) error
	// CountBranches counts the branches of a store among branchIDs.
	CountBranches(ctx context.Context, storeID uuid.UUID, branchIDs []uuid.UUID) (int64, error)
}

type branchService struct {
	branchRepository repositories.BranchRepository
	storeRepository  repositories.StoreRepository
}

func NewBranchService(
	branchRepository repositories.BranchRepository,
	storeRepository repositories.StoreRepository,
) BranchService {
	return &branchService{
		branchRepository: branchRepository,
		storeRepository:  storeRepository,
	}
}

func (q *branchService) FindBranches(ctx context.Context, request *models.BranchFilter) ([]*models.Branch, int64, error) {
	ctxt := "BranchService-FindBranches"
	response, total, err := q.branchRepository.FindBranches(ctx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindBranches")
	}
	return response, total, err
}

func (q *branchService) FindBranch(ctx context.Context, tx pgx.Tx, request *models.BranchFilter) (*models.Branch, error) {
	ctxt := "BranchService-FindBranch"
	response, err := q.branchRepository.FindBranch(ctx, tx, request)
	if err != nil && !errors.Is(err, models.ErrBranchNotFound) {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrFindBranch")
	}
	return response, err
}

func (q *branchService) CreateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	ctxt := "BranchService-CreateBranch"
	response, err := q.branchRepository.CreateBranch(ctx, tx, request)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCreateBranch")
		return nil, err
	}
	if err = q.storeRepository.SeedBranch(ctx, tx, response.ID, request.CreatedAt); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrSeedBranch")
		return nil, err
	}
	return response, nil
}

func (q *branchService) UpdateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	ctxt := "BranchService-UpdateBranch"
	response, err := q.branchRepository.UpdateBranch(ctx, tx, request)
	if err != nil {
		if !errors.Is(err, models.ErrBranchNotFound) {
			helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrUpdateBranch")
		}
		return nil, err
	}
	return response, nil
}

func (q *branchService) DeleteBranch(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, at time.Time) error {
	ctxt := "BranchService-DeleteBranch"
	branch, err := q.FindBranch(ctx, tx, models.NewBranchFilter().WithStoreIDs(storeID).WithBranchIDs(branchID))
	if err != nil {
		return err
	}
	if branch.IsHeadOffice {
		return helper.Conflict("The head office cannot be deleted.")
	}
	if err = q.branchRepository.DeleteBranch(ctx, tx, branchID, at); err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrDeleteBranch")
	}
	return err
}

func (q *branchService) CountBranches(ctx context.Context, storeID uuid.UUID, branchIDs []uuid.UUID) (int64, error) {
	ctxt := "BranchService-CountBranches"
	response, err := q.branchRepository.CountBranches(ctx, storeID, branchIDs)
	if err != nil {
		helper.Log(ctx, slog.LevelError, err.Error(), ctxt, "ErrCountBranches")
	}
	return response, err
}
