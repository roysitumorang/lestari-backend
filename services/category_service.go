package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type CategoryService interface {
	FindCategories(
		ctx context.Context,
		request *models.CategoryFilter,
	) ([]*models.Category, int64, error)
	FindCategory(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CategoryFilter,
	) (*models.Category, error)
	CreateCategory(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Category,
	) (*models.Category, error)
	UpdateCategory(
		ctx context.Context,
		tx pgx.Tx,
		request *models.Category,
	) (*models.Category, error)
	DeleteCategories(
		ctx context.Context,
		tx pgx.Tx,
		request *models.CategoryFilter,
		deletion *models.Deletion,
	) error
}

type categoryService struct {
	categoryRepository repositories.CategoryRepository
}

func NewCategoryService(
	categoryRepository repositories.CategoryRepository,
) CategoryService {
	return &categoryService{
		categoryRepository: categoryRepository,
	}
}

func (q *categoryService) FindCategories(
	ctx context.Context,
	request *models.CategoryFilter,
) ([]*models.Category, int64, error) {
	response, total, err := q.categoryRepository.FindCategories(ctx, request)
	return response, total, err
}

func (q *categoryService) FindCategory(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CategoryFilter,
) (*models.Category, error) {
	response, err := q.categoryRepository.FindCategory(ctx, tx, request)
	return response, err
}

func (q *categoryService) CreateCategory(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Category,
) (*models.Category, error) {
	response, err := q.categoryRepository.CreateCategory(ctx, tx, request)
	return response, err
}

func (q *categoryService) UpdateCategory(
	ctx context.Context,
	tx pgx.Tx,
	request *models.Category,
) (*models.Category, error) {
	response, err := q.categoryRepository.UpdateCategory(ctx, tx, request)
	return response, err
}

// DeleteCategories deletes every category of the filter or none: a missing id is ErrCategoryNotFound.
func (q *categoryService) DeleteCategories(
	ctx context.Context,
	tx pgx.Tx,
	request *models.CategoryFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.categoryRepository.DeleteCategories(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.CategoryIDs)) {
		return models.ErrCategoryNotFound
	}
	return nil
}
