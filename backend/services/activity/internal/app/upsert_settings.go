package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func UpsertSettings(ctx context.Context, repository SettingsWriter, userID string, settings domain.UserSettings) error {
	return repository.UpsertSettings(ctx, userID, settings)
}
