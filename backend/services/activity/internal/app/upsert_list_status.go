package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func UpsertListStatus(ctx context.Context, repository ListStatusWriter, userID string, catalogID int64, kind string, status domain.ListStatus) error {
	return repository.UpsertListStatus(ctx, userID, catalogID, kind, status)
}
