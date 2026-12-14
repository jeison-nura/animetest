package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func ListAnime(ctx context.Context, repository AnimeListReader, userID string) ([]domain.ListEntry, error) {
	return repository.ListAnime(ctx, userID)
}
