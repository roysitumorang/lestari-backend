package services

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type PaymentMethodService interface {
	FindPaymentMethods(
		ctx context.Context,
		request *models.PaymentMethodFilter,
	) ([]*models.PaymentMethod, int64, error)
	FindPaymentMethod(
		ctx context.Context,
		tx pgx.Tx,
		request *models.PaymentMethodFilter,
	) (*models.PaymentMethod, error)
	CreatePaymentMethod(
		ctx context.Context,
		tx pgx.Tx,
		request *models.PaymentMethod,
	) (*models.PaymentMethod, error)
	UpdatePaymentMethod(
		ctx context.Context,
		tx pgx.Tx,
		request *models.PaymentMethod,
	) (*models.PaymentMethod, error)
	DeletePaymentMethods(
		ctx context.Context,
		tx pgx.Tx,
		request *models.PaymentMethodFilter,
		deletion *models.Deletion,
	) error
}

type paymentMethodService struct {
	paymentMethodRepository repositories.PaymentMethodRepository
}

func NewPaymentMethodService(
	paymentMethodRepository repositories.PaymentMethodRepository,
) PaymentMethodService {
	return &paymentMethodService{
		paymentMethodRepository: paymentMethodRepository,
	}
}

func (q *paymentMethodService) FindPaymentMethods(
	ctx context.Context,
	request *models.PaymentMethodFilter,
) ([]*models.PaymentMethod, int64, error) {
	response, total, err := q.paymentMethodRepository.FindPaymentMethods(ctx, request)
	return response, total, err
}

func (q *paymentMethodService) FindPaymentMethod(
	ctx context.Context,
	tx pgx.Tx,
	request *models.PaymentMethodFilter,
) (*models.PaymentMethod, error) {
	response, err := q.paymentMethodRepository.FindPaymentMethod(ctx, tx, request)
	return response, err
}

func (q *paymentMethodService) CreatePaymentMethod(
	ctx context.Context,
	tx pgx.Tx,
	request *models.PaymentMethod,
) (*models.PaymentMethod, error) {
	if err := q.validate(ctx, tx, request, true); err != nil {
		return nil, err
	}
	response, err := q.paymentMethodRepository.CreatePaymentMethod(ctx, tx, request)
	return response, err
}

func (q *paymentMethodService) UpdatePaymentMethod(
	ctx context.Context,
	tx pgx.Tx,
	request *models.PaymentMethod,
) (*models.PaymentMethod, error) {
	if err := q.validate(ctx, tx, request, false); err != nil {
		return nil, err
	}
	response, err := q.paymentMethodRepository.UpdatePaymentMethod(ctx, tx, request)
	return response, err
}

// DeletePaymentMethods deletes every payment method of the filter or none: a missing id is ErrPaymentMethodNotFound.
func (q *paymentMethodService) DeletePaymentMethods(
	ctx context.Context,
	tx pgx.Tx,
	request *models.PaymentMethodFilter,
	deletion *models.Deletion,
) error {
	deleted, err := q.paymentMethodRepository.DeletePaymentMethods(ctx, tx, request, deletion)
	if err != nil {
		return err
	}
	if deleted != int64(len(request.PaymentMethodIDs)) {
		return models.ErrPaymentMethodNotFound
	}
	return nil
}
