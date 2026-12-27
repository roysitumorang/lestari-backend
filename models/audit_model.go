package models

import (
	"context"
	"time"
	"uuid"
)

// Auditor is who changes data in a request or a job. It travels in the context, so every write can say who made it
// (created_by, updated_by, deleted_by, and the activity log).
type Auditor struct {
	UserID,
	StoreID uuid.UUID
	IPAddress,
	UserAgent string
}

type auditorKey struct{}

// WithAuditor returns a context whose writes are made by auditor.
func WithAuditor(ctx context.Context, auditor *Auditor) context.Context {
	return context.WithValue(ctx, auditorKey{}, auditor)
}

// AuditorOf is who writes in a context. Without one it is empty, and the database refuses the write.
func AuditorOf(ctx context.Context) *Auditor {
	if response, ok := ctx.Value(auditorKey{}).(*Auditor); ok {
		return response
	}
	return &Auditor{}
}

// Deletion is when and why something is deleted.
type Deletion struct {
	At     time.Time
	Reason string
}

// DeleteRequest is the body of the endpoints that delete one record.
type DeleteRequest struct {
	DeletionReason string `json:"deletion_reason" example:"Entered twice"`
}
