package sanitizers

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/models"
)

// SyncSince reads ?since= of GET /sync: the synced_at of the last download, or the zero time for everything.
func SyncSince(c fiber.Ctx) (time.Time, error) {
	value := c.Query("since")
	if value == "" {
		return time.Time{}, nil
	}
	response, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return response, helper.Invalid("since", "Use an ISO 8601 date-time.")
	}
	return response, nil
}

// ValidateSyncUpload reads the body of POST /sync. Only its size is checked here: each record is judged on its
// own, so a bad one does not hold the others back.
func ValidateSyncUpload(c fiber.Ctx) (*models.SyncUpload, error) {
	ctxt := "SyncSanitizer-ValidateSyncUpload"
	response, err := Decode[models.SyncUpload](c)
	if err != nil {
		helper.Log(c.Context(), slog.LevelError, err.Error(), ctxt, "ErrDecode")
		return nil, err
	}
	if n := len(response.Shifts) + len(response.FinanceEntries) + len(response.Sales) + len(response.Returns); n > models.SyncPushLimit {
		return nil, helper.Invalid("sales", "Send at most {n} records at a time.", "n", models.SyncPushLimit)
	}
	return response, nil
}
