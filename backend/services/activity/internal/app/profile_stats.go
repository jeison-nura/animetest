package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func ProfileStats(ctx context.Context, repository ProfileStatsReader, userID string) ([]domain.ProfileStat, error) {
	return repository.Stats(ctx, userID)
}
