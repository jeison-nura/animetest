package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

func GetSettings(ctx context.Context, repository SettingsReader, userID string) (*domain.UserSettings, error) {
	return repository.Settings(ctx, userID)
}
