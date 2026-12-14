package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func Achievements(ctx context.Context, repository AchievementsReader, userID string) ([]domain.Achievement, error) {
	return repository.Achievements(ctx, userID)
}
