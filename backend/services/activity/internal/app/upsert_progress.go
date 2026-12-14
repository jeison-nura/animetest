package app

import (
	"context"
	"time"

	"mnglib/activity/internal/domain"
)

func UpsertProgress(ctx context.Context, repository ProgressWriter, userID string, progress domain.Progress, now func() time.Time) error {
	progress.UpdatedAt = now()
	return repository.UpsertProgress(ctx, userID, progress)
}
