package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func ContinueWatching(ctx context.Context, repository ContinueWatchingReader, userID string) ([]domain.WatchProgress, error) {
	return repository.ContinueWatching(ctx, userID)
}
