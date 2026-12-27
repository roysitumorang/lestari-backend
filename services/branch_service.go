package services

import (
	"context"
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
	DeleteBranch(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, deletion *models.Deletion) error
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
	response, total, err := q.branchRepository.FindBranches(ctx, request)
	return response, total, err
}

func (q *branchService) FindBranch(ctx context.Context, tx pgx.Tx, request *models.BranchFilter) (*models.Branch, error) {
	response, err := q.branchRepository.FindBranch(ctx, tx, request)
	return response, err
}

func (q *branchService) CreateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	response, err := q.branchRepository.CreateBranch(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	if err = q.storeRepository.SeedBranch(ctx, tx, response.ID, request.CreatedAt); err != nil {
		return nil, err
	}
	return response, nil
}

func (q *branchService) UpdateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	response, err := q.branchRepository.UpdateBranch(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	return response, nil
}

func (q *branchService) DeleteBranch(ctx context.Context, tx pgx.Tx, storeID, branchID uuid.UUID, deletion *models.Deletion) error {
	ctxt := "BranchService-DeleteBranch"
	branch, err := q.FindBranch(ctx, tx, models.NewBranchFilter().WithStoreIDs(storeID).WithBranchIDs(branchID))
	if err != nil {
		return err
	}
	if branch.IsHeadOffice {
		return helper.Conflict("The head office cannot be deleted.")
	}
	if err = q.branchRepository.DeleteBranch(ctx, tx, branchID, deletion); err != nil {
		helper.LogError(ctx, err, ctxt, "ErrDeleteBranch")
	}
	return err
}

func (q *branchService) CountBranches(ctx context.Context, storeID uuid.UUID, branchIDs []uuid.UUID) (int64, error) {
	response, err := q.branchRepository.CountBranches(ctx, storeID, branchIDs)
	return response, err
}
