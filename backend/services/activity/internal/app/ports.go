package app

import (
	"context"

	"mnglib/activity/internal/domain"
)

type AnimeListReader interface {
	ListAnime(ctx context.Context, userID string) ([]domain.ListEntry, error)
}

type MangaListReader interface {
	ListManga(ctx context.Context, userID string) ([]domain.ListEntry, error)
}

type ListStatusWriter interface {
	UpsertListStatus(ctx context.Context, userID string, catalogID int64, kind string, status domain.ListStatus) error
}

type ProgressWriter interface {
	UpsertProgress(ctx context.Context, userID string, progress domain.Progress) error
}

type RecentActivityReader interface {
	RecentActivity(ctx context.Context, userID string, limit int) ([]domain.ActivityItem, error)
}

type WatchHistoryReader interface {
	WatchHistory(ctx context.Context, userID string) ([]domain.ActivityItem, error)
}

type ContinueWatchingReader interface {
	ContinueWatching(ctx context.Context, userID string) ([]domain.WatchProgress, error)
}

type ProfileStatsReader interface {
	Stats(ctx context.Context, userID string) ([]domain.ProfileStat, error)
}

type GenreAffinitiesReader interface {
	GenreAffinities(ctx context.Context, userID string) ([]domain.GenreAffinity, error)
}

type AchievementsReader interface {
	Achievements(ctx context.Context, userID string) ([]domain.Achievement, error)
}

type SettingsReader interface {
	Settings(ctx context.Context, userID string) (*domain.UserSettings, error)
}

type SettingsWriter interface {
	UpsertSettings(ctx context.Context, userID string, settings domain.UserSettings) error
}

// Repo is the full persistence port implemented by the PostgreSQL adapter.
type Repo interface {
	AnimeListReader
	MangaListReader
	ListStatusWriter
	ProgressWriter
	RecentActivityReader
	WatchHistoryReader
	ContinueWatchingReader
	ProfileStatsReader
	GenreAffinitiesReader
	AchievementsReader
	SettingsReader
	SettingsWriter
}
