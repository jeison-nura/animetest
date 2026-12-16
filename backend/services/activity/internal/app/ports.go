package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

// Repo is the persistence port implemented by the PostgreSQL adapter.
type Repo interface {
	ListAnime(ctx context.Context, userID string) ([]domain.ListEntry, error)
	ListManga(ctx context.Context, userID string) ([]domain.ListEntry, error)
	UpsertListStatus(ctx context.Context, userID string, catalogID int64, kind string, status domain.ListStatus) error
	RemoveFromList(ctx context.Context, userID string, catalogID int64) error
	UpsertProgress(ctx context.Context, userID string, progress domain.Progress) error
	RecentActivity(ctx context.Context, userID string, limit int) ([]domain.ActivityItem, error)
	WatchHistory(ctx context.Context, userID string) ([]domain.ActivityItem, error)
	ContinueWatching(ctx context.Context, userID string) ([]domain.WatchProgress, error)
	Stats(ctx context.Context, userID string) ([]domain.ProfileStat, error)
	GenreAffinities(ctx context.Context, userID string) ([]domain.GenreAffinity, error)
	ListNotifications(ctx context.Context, userID string, limit int) ([]domain.Notification, error)
	Achievements(ctx context.Context, userID string) ([]domain.Achievement, error)
	Settings(ctx context.Context, userID string) (*domain.UserSettings, error)
	UpsertSettings(ctx context.Context, userID string, settings domain.UserSettings) error
}
