package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func GenreAffinities(ctx context.Context, repository GenreAffinitiesReader, userID string) ([]domain.GenreAffinity, error) {
	return repository.GenreAffinities(ctx, userID)
}
