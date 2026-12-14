package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func WatchHistory(ctx context.Context, repository WatchHistoryReader, userID string) ([]domain.ActivityItem, error) {
	return repository.WatchHistory(ctx, userID)
}
