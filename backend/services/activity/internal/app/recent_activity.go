package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func RecentActivity(ctx context.Context, repository RecentActivityReader, userID string) ([]domain.ActivityItem, error) {
	return repository.RecentActivity(ctx, userID, 5)
}
