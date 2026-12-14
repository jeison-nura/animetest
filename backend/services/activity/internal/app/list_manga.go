package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func ListManga(ctx context.Context, repository MangaListReader, userID string) ([]domain.ListEntry, error) {
	return repository.ListManga(ctx, userID)
}
