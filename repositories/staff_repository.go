package repositories

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/models"
)

// StaffRepository manages the users of a store other than its owner.
type StaffRepository interface {
	FindStaffs(ctx context.Context, request *models.StaffFilter) ([]*models.Staff, int64, error)
	FindStaff(ctx context.Context, tx pgx.Tx, request *models.StaffFilter) (*models.Staff, error)
	// CreateStaff creates an invited account; an email in use is
	// ErrEmailTaken.
	CreateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff, passwordHash string) (*models.Staff, error)
	// UpdateStaff writes only the attributes that differ from the stored ones; empty hashes keep the secrets.
	UpdateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff, passwordHash string) (*models.Staff, error)
	// DeleteStaffs marks staff members as deleted, ends their sessions and returns how many went.
	DeleteStaffs(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, staffIDs []uuid.UUID, deletion *models.Deletion) (int64, error)
}

type staffRepository struct {
	base
}

func NewStaffRepository(
	dbRead,
	dbWrite *pgxpool.Pool,
) StaffRepository {
	return &staffRepository{base{dbRead: dbRead, dbWrite: dbWrite}}
}

const staffColumns = `t.id
	, t.store_id
	, t.name
	, t.email
	, t.phone
	, t.role
	, t.branch_id
	, (SELECT JSON_BUILD_OBJECT('id', r.id, 'name', r.name) FROM branches r WHERE r.id = t.branch_id) AS branch
	, t.address
	, t.status
	, t.last_login_at
	, t.created_at
	, t.updated_at`

// staffSortings maps the sortable fields to their SQL expressions.
var staffSortings = map[string]string{
	"id":            "t.id",
	"created_at":    "t.created_at",
	"updated_at":    "t.updated_at",
	"name":          "t.name",
	"email":         "t.email",
	"phone":         "t.phone",
	"role":          "t.role",
	"branch_id":     "t.branch_id",
	"address":       "t.address",
	"status":        "t.status",
	"last_login_at": "t.last_login_at",
	"branch.name":   "(SELECT r.name FROM branches r WHERE r.id = t.branch_id)",
}

func (q *staffRepository) buildCondition(request *models.StaffFilter) *conditions {
	response := &conditions{}
	response.raw("t.deleted_at IS NULL")
	response.raw("t.role <> 'owner'")
	if len(request.StaffIDs) > 0 {
		response.add("t.id = ANY($%d)", request.StaffIDs)
	}
	if len(request.StoreIDs) > 0 {
		response.add("t.store_id = ANY($%d)", request.StoreIDs)
	}
	if request.Role != nil {
		response.add("t.role = $%d", *request.Role)
	}
	if request.Status != nil {
		response.add("t.status = $%d", *request.Status)
	}
	if request.BranchID != nil {
		response.add("t.branch_id = $%d", *request.BranchID)
	}
	if request.Keyword != "" {
		response.add("(t.name ILIKE $%d OR t.email ILIKE $%d OR t.phone ILIKE $%d)", "%"+request.Keyword+"%")
	}
	return response
}

func (q *staffRepository) FindStaffs(ctx context.Context, request *models.StaffFilter) ([]*models.Staff, int64, error) {
	ctxt := "StaffRepository-FindStaffs"
	condition := q.buildCondition(request)
	total, err := queryValue[int64](ctx, q.dbRead, ctxt, "SELECT COUNT(1) FROM users t "+condition.where(), condition.params...)
	if err != nil || total == 0 {
		return []*models.Staff{}, 0, err
	}
	response, err := queryRows[models.Staff](ctx, q.dbRead, ctxt, "SELECT "+staffColumns+" FROM users t "+condition.where()+
		orderBy(request.Sortings, staffSortings, "t.name")+paginate(request.Limit, request.Page), condition.params...)
	return response, total, err
}

func (q *staffRepository) FindStaff(ctx context.Context, tx pgx.Tx, request *models.StaffFilter) (*models.Staff, error) {
	ctxt := "StaffRepository-FindStaff"
	condition := q.buildCondition(request)
	response, err := queryRow[models.Staff](ctx, q.reader(tx), ctxt, "SELECT "+staffColumns+" FROM users t "+condition.where()+" LIMIT 1"+lockRow(tx), condition.params...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrStaffNotFound
	}
	return response, err
}

func (q *staffRepository) CreateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff, passwordHash string) (*models.Staff, error) {
	ctxt := "StaffRepository-CreateStaff"
	id, err := queryValue[uuid.UUID](ctx, tx, ctxt, `INSERT INTO users (
		store_id
		, branch_id
		, name
		, email
		, password_hash
		, phone
		, role
		, address
		, status
		, notifications
		, created_at
		, updated_at
		, created_by
		, updated_by
	) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12, $13, $13)
	RETURNING id`,
		request.StoreID,
		request.BranchID,
		request.Name,
		request.Email,
		passwordHash,
		request.Phone,
		request.Role,
		request.Address,
		request.Status,
		models.DefaultNotifications,
		request.CreatedAt,
		request.UpdatedAt,
		by(ctx),
	)
	if IsUniqueViolation(err) {
		return nil, models.ErrEmailTaken
	}
	if IsForeignKeyViolation(err) {
		return nil, models.ErrReferenceNotFound
	}
	if err != nil {
		return nil, err
	}
	if err = auditNew(ctx, tx, ctxt, "users", request.CreatedAt, id); err != nil {
		return nil, err
	}
	return q.FindStaff(ctx, tx, models.NewStaffFilter().WithStaffIDs(id))
}

func (q *staffRepository) UpdateStaff(ctx context.Context, tx pgx.Tx, request *models.Staff, passwordHash string) (*models.Staff, error) {
	ctxt := "StaffRepository-UpdateStaff"
	current, err := queryRow[models.Staff](ctx, tx, ctxt, `SELECT t.name
		, t.email
		, t.phone
		, t.role
		, t.branch_id
		, t.address
	FROM users t
	WHERE t.id = $1
		AND t.store_id = $2
		AND t.role <> 'owner'
		AND t.deleted_at IS NULL
	FOR NO KEY UPDATE`, request.ID, request.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrStaffNotFound
	}
	if err != nil {
		return nil, err
	}
	var update changes
	update.set(current.Name != request.Name, "name", request.Name)
	update.set(current.Email != request.Email, "email", request.Email)
	update.set(!equalPtr(current.Phone, request.Phone), "phone", request.Phone)
	update.set(current.Role != request.Role, "role", request.Role)
	update.set(!equalPtr(current.BranchID, request.BranchID), "branch_id", request.BranchID)
	update.set(!equalPtr(current.Address, request.Address), "address", request.Address)
	// a hash differs from the stored one even for the same secret, so a secret that was sent is always written
	update.set(passwordHash != "", "password_hash", passwordHash)
	err = update.apply(ctx, tx, ctxt, "users", request.ID, request.UpdatedAt)
	if IsUniqueViolation(err) {
		return nil, models.ErrEmailTaken
	}
	if IsForeignKeyViolation(err) {
		return nil, models.ErrReferenceNotFound
	}
	if err != nil {
		return nil, err
	}
	return q.FindStaff(ctx, tx, models.NewStaffFilter().WithStaffIDs(request.ID))
}

func (q *staffRepository) DeleteStaffs(ctx context.Context, tx pgx.Tx, storeID uuid.UUID, staffIDs []uuid.UUID, deletion *models.Deletion) (int64, error) {
	ctxt := "StaffRepository-DeleteStaffs"
	deleted, err := deleteRows(ctx, tx, ctxt, "users", "WHERE t.id = ANY($1) AND t.store_id = $2 AND t.role <> 'owner' AND t.deleted_at IS NULL", []any{staffIDs, storeID}, deletion)
	if err != nil {
		return 0, err
	}
	_, err = execute(ctx, tx, ctxt, "UPDATE refresh_tokens SET revoked_at = $2 WHERE user_id = ANY($1) AND revoked_at IS NULL", staffIDs, deletion.At)
	return deleted, err
}
