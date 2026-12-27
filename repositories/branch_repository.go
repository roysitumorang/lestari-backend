package repositories

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

type BranchRepository interface {
	FindBranches(ctx context.Context, request *models.BranchFilter) ([]*models.Branch, int64, error)
	FindBranch(ctx context.Context, tx pgx.Tx, request *models.BranchFilter) (*models.Branch, error)
	// CreateBranch creates a branch.
	CreateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error)
	// UpdateBranch writes only the attributes that differ from the stored ones.
	UpdateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error)
	// DeleteBranch marks a branch and its users as deleted.
	DeleteBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, deletion *models.Deletion) error
	// CountBranches counts the branches of a store among branchIDs.
	CountBranches(ctx context.Context, storeID uuid.UUID, branchIDs []uuid.UUID) (int64, error)
}

type branchRepository struct {
	base
}

func NewBranchRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) BranchRepository {
	return &branchRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

const branchColumns = `t.id
	, t.store_id
	, t.name
	, t.code
	, t.manager_name
	, t.phone
	, t.email
	, t.address
	, t.is_head_office
	, t.created_at
	, t.updated_at`

// branchSortings maps the sortable fields to their SQL expressions.
var branchSortings = map[string]string{
	"id":             "t.id",
	"created_at":     "t.created_at",
	"updated_at":     "t.updated_at",
	"name":           "t.name",
	"code":           "t.code",
	"manager_name":   "t.manager_name",
	"phone":          "t.phone",
	"email":          "t.email",
	"address":        "t.address",
	"is_head_office": "t.is_head_office",
}

func (q *branchRepository) buildCondition(request *models.BranchFilter) *conditions {
	response := &conditions{}
	response.raw("t.deleted_at IS NULL")
	if len(request.BranchIDs) > 0 {
		response.add("t.id = ANY($%d)", request.BranchIDs)
	}
	if len(request.StoreIDs) > 0 {
		response.add("t.store_id = ANY($%d)", request.StoreIDs)
	}
	if request.Keyword != "" {
		response.add("(t.name ILIKE $%d OR t.code ILIKE $%d)", "%"+request.Keyword+"%")
	}
	return response
}

func (q *branchRepository) FindBranches(ctx context.Context, request *models.BranchFilter) ([]*models.Branch, int64, error) {
	ctxt := "BranchRepository-FindBranches"
	condition := q.buildCondition(request)
	total, err := queryValue[int64](ctx, q.dbRead, ctxt, "SELECT COUNT(1) FROM branches t "+condition.where(), condition.params...)
	if err != nil || total == 0 {
		return []*models.Branch{}, 0, err
	}
	response, err := queryRows[models.Branch](ctx, q.dbRead, ctxt, "SELECT "+branchColumns+" FROM branches t "+condition.where()+
		orderBy(request.Sortings, branchSortings, "t.is_head_office DESC, t.name")+paginate(request.Limit, request.Page), condition.params...)
	return response, total, err
}

func (q *branchRepository) FindBranch(ctx context.Context, tx pgx.Tx, request *models.BranchFilter) (*models.Branch, error) {
	ctxt := "BranchRepository-FindBranch"
	condition := q.buildCondition(request)
	response, err := queryRow[models.Branch](ctx, q.reader(tx), ctxt, "SELECT "+branchColumns+" FROM branches t "+condition.where()+" LIMIT 1"+lockRow(tx), condition.params...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrBranchNotFound
	}
	return response, err
}

func (q *branchRepository) CreateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	ctxt := "BranchRepository-CreateBranch"
	id, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO branches (
		store_id
		, name
		, code
		, manager_name
		, phone
		, email
		, address
		, created_at
		, updated_at
		, created_by
		, updated_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
	RETURNING id`,
		request.StoreID,
		request.Name,
		request.Code,
		request.ManagerName,
		request.Phone,
		request.Email,
		request.Address,
		request.CreatedAt,
		request.UpdatedAt,
		by(ctx),
	)
	if err != nil {
		return nil, err
	}
	if err = auditNew(ctx, tx, ctxt, "branches", request.CreatedAt, id); err != nil {
		return nil, err
	}
	return q.FindBranch(ctx, tx, models.NewBranchFilter().WithBranchIDs(id))
}

func (q *branchRepository) UpdateBranch(ctx context.Context, tx pgx.Tx, request *models.Branch) (*models.Branch, error) {
	ctxt := "BranchRepository-UpdateBranch"
	current, err := queryRow[models.Branch](ctx, tx, ctxt, `SELECT t.name
		, t.code
		, t.manager_name
		, t.phone
		, t.email
		, t.address
	FROM branches t
	WHERE t.id = $1
		AND t.store_id = $2
		AND t.deleted_at IS NULL
	FOR NO KEY UPDATE`, request.ID, request.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrBranchNotFound
	}
	if err != nil {
		return nil, err
	}
	var update changes
	update.set(current.Name != request.Name, "name", request.Name)
	update.set(!equalPtr(current.Code, request.Code), "code", request.Code)
	update.set(!equalPtr(current.ManagerName, request.ManagerName), "manager_name", request.ManagerName)
	update.set(!equalPtr(current.Phone, request.Phone), "phone", request.Phone)
	update.set(!equalPtr(current.Email, request.Email), "email", request.Email)
	update.set(!equalPtr(current.Address, request.Address), "address", request.Address)
	if err = update.apply(ctx, tx, ctxt, "branches", request.ID, request.UpdatedAt); err != nil {
		return nil, err
	}
	return q.FindBranch(ctx, tx, models.NewBranchFilter().WithBranchIDs(request.ID))
}

func (q *branchRepository) DeleteBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID, deletion *models.Deletion) error {
	ctxt := "BranchRepository-DeleteBranch"
	if _, err := deleteRows(ctx, tx, ctxt, "users", "WHERE t.branch_id = $1 AND t.deleted_at IS NULL", []any{branchID}, deletion); err != nil {
		return err
	}
	_, err := deleteRows(ctx, tx, ctxt, "branches", "WHERE t.id = $1 AND t.deleted_at IS NULL", []any{branchID}, deletion)
	return err
}

func (q *branchRepository) CountBranches(ctx context.Context, storeID uuid.UUID, branchIDs []uuid.UUID) (int64, error) {
	ctxt := "BranchRepository-CountBranches"
	return queryValue[int64](ctx, q.dbRead, ctxt, `SELECT COUNT(1)
	FROM branches t
	WHERE t.id = ANY($1)
		AND t.store_id = $2
		AND t.deleted_at IS NULL`, branchIDs, storeID)
}
