package services

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
)

type NotificationService interface {
	// Notify stores a notification; with a nil tx it is written directly.
	Notify(ctx context.Context, tx pgx.Tx, request *models.Notification) error
	FindNotifications(ctx context.Context, request *models.NotificationFilter) ([]*models.Notification, int64, error)
	FindNotification(ctx context.Context, storeID, notificationID uuid.UUID) (*models.Notification, error)
	CountUnread(ctx context.Context, storeID, branchID uuid.UUID) (int64, error)
	// MarkRead marks a notification as read and returns it.
	MarkRead(ctx context.Context, storeID, notificationID uuid.UUID, at time.Time) (*models.Notification, error)
	MarkAllRead(ctx context.Context, storeID, branchID uuid.UUID, at time.Time) (int64, error)
}

type notificationService struct {
	notificationRepository repositories.NotificationRepository
}

func NewNotificationService(
	notificationRepository repositories.NotificationRepository,
) NotificationService {
	return &notificationService{
		notificationRepository: notificationRepository,
	}
}

func (q *notificationService) Notify(ctx context.Context, tx pgx.Tx, request *models.Notification) error {
	err := q.notificationRepository.CreateNotification(ctx, tx, request)
	return err
}

func (q *notificationService) FindNotifications(ctx context.Context, request *models.NotificationFilter) ([]*models.Notification, int64, error) {
	response, total, err := q.notificationRepository.FindNotifications(ctx, request)
	return response, total, err
}

func (q *notificationService) FindNotification(ctx context.Context, storeID, notificationID uuid.UUID) (*models.Notification, error) {
	response, err := q.notificationRepository.FindNotification(ctx, storeID, notificationID)
	return response, err
}

func (q *notificationService) CountUnread(ctx context.Context, storeID, branchID uuid.UUID) (int64, error) {
	response, err := q.notificationRepository.CountUnread(ctx, storeID, branchID)
	return response, err
}

func (q *notificationService) MarkRead(ctx context.Context, storeID, notificationID uuid.UUID, at time.Time) (*models.Notification, error) {
	if err := q.notificationRepository.MarkRead(ctx, storeID, notificationID, at); err != nil {
		return nil, err
	}
	return q.FindNotification(ctx, storeID, notificationID)
}

func (q *notificationService) MarkAllRead(ctx context.Context, storeID, branchID uuid.UUID, at time.Time) (int64, error) {
	response, err := q.notificationRepository.MarkAllRead(ctx, storeID, branchID, at)
	return response, err
}
