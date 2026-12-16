package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mnglib/activity/internal/app"
	"mnglib/activity/internal/domain"
)

type Repo struct {
	db *gorm.DB
}

var _ app.Repo = (*Repo)(nil)

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

type listEntryRecord struct {
	CatalogID int64             `gorm:"column:catalog_id"`
	Status    domain.ListStatus `gorm:"column:status"`
}

func (r *Repo) ListAnime(ctx context.Context, userID string) ([]domain.ListEntry, error) {
	return r.listByKind(ctx, userID, "anime")
}

func (r *Repo) ListManga(ctx context.Context, userID string) ([]domain.ListEntry, error) {
	return r.listByKind(ctx, userID, "manga")
}

func (r *Repo) listByKind(ctx context.Context, userID, kind string) ([]domain.ListEntry, error) {
	var records []listEntryRecord
	err := r.db.WithContext(ctx).
		Table("user_lists").
		Select("catalog_id, status").
		Where("user_id = ? AND kind = ?", userID, kind).
		Order("updated_at DESC").
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list %s entries: %w", kind, err)
	}

	entries := make([]domain.ListEntry, 0, len(records))
	for _, record := range records {
		entries = append(entries, domain.ListEntry{
			CatalogID: record.CatalogID,
			Kind:      kind,
			Status:    record.Status,
		})
	}
	return entries, nil
}

func (r *Repo) UpsertListStatus(ctx context.Context, userID string, catalogID int64, kind string, status domain.ListStatus) error {
	record := struct {
		UserID    string            `gorm:"column:user_id"`
		CatalogID int64             `gorm:"column:catalog_id"`
		Kind      string            `gorm:"column:kind"`
		Status    domain.ListStatus `gorm:"column:status"`
	}{UserID: userID, CatalogID: catalogID, Kind: kind, Status: status}

	err := r.db.WithContext(ctx).
		Table("user_lists").
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "catalog_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"status":     status,
				"updated_at": gorm.Expr("now()"),
			}),
		}).
		Create(&record).Error
	if err != nil {
		return fmt.Errorf("upsert list status: %w", err)
	}
	return nil
}

func (r *Repo) RemoveFromList(ctx context.Context, userID string, catalogID int64) error {
	err := r.db.WithContext(ctx).
		Exec("DELETE FROM user_lists WHERE user_id = ? AND catalog_id = ?", userID, catalogID).Error
	if err != nil {
		return fmt.Errorf("remove from list: %w", err)
	}
	return nil
}

func (r *Repo) UpsertProgress(ctx context.Context, userID string, p domain.Progress) error {
	record := struct {
		UserID    string    `gorm:"column:user_id"`
		CatalogID int64     `gorm:"column:catalog_id"`
		Episode   string    `gorm:"column:episode"`
		Progress  int       `gorm:"column:progress"`
		Provider  string    `gorm:"column:provider"`
		UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false"`
	}{
		UserID: userID, CatalogID: p.CatalogID, Episode: p.Episode,
		Progress: p.Progress, Provider: p.Provider, UpdatedAt: p.UpdatedAt,
	}

	err := r.db.WithContext(ctx).
		Table("progress").
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}, {Name: "catalog_id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"episode":    p.Episode,
				"progress":   p.Progress,
				"provider":   p.Provider,
				"updated_at": p.UpdatedAt,
			}),
		}).
		Create(&record).Error
	if err != nil {
		return fmt.Errorf("upsert progress: %w", err)
	}
	return nil
}

type activityItemRecord struct {
	ID     int64  `gorm:"column:id"`
	Title  string `gorm:"column:title"`
	Ep     string `gorm:"column:ep"`
	Rating int    `gorm:"column:rating"`
	Color  string `gorm:"column:color"`
	Date   string `gorm:"column:date"`
}

func (r *Repo) RecentActivity(ctx context.Context, userID string, limit int) ([]domain.ActivityItem, error) {
	return r.activity(ctx, userID, limit)
}

func (r *Repo) WatchHistory(ctx context.Context, userID string) ([]domain.ActivityItem, error) {
	return r.activity(ctx, userID, 100)
}

func (r *Repo) activity(ctx context.Context, userID string, limit int) ([]domain.ActivityItem, error) {
	var records []activityItemRecord
	err := r.db.WithContext(ctx).
		Table("activity_items").
		Select("id, title, ep, rating, color, to_char(created_at, 'YYYY-MM-DD HH24:MI') AS date").
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
	}

	items := make([]domain.ActivityItem, 0, len(records))
	for _, record := range records {
		items = append(items, domain.ActivityItem{
			ID: record.ID, Title: record.Title, Ep: record.Ep,
			Rating: record.Rating, Color: record.Color, Date: record.Date,
		})
	}
	return items, nil
}

type watchProgressRecord struct {
	CatalogID int64     `gorm:"column:catalog_id"`
	Episode   string    `gorm:"column:episode"`
	Progress  int       `gorm:"column:progress"`
	Provider  string    `gorm:"column:provider"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false"`
}

func (r *Repo) ContinueWatching(ctx context.Context, userID string) ([]domain.WatchProgress, error) {
	var records []watchProgressRecord
	err := r.db.WithContext(ctx).
		Table("progress").
		Select("catalog_id, episode, progress, provider, updated_at").
		Where("user_id = ? AND progress > 0", userID).
		Order("updated_at DESC").
		Limit(20).
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list continue watching: %w", err)
	}

	items := make([]domain.WatchProgress, 0, len(records))
	for _, record := range records {
		items = append(items, domain.WatchProgress{
			CatalogID: record.CatalogID, Episode: record.Episode,
			Progress: record.Progress, Provider: record.Provider,
			UpdatedAt: record.UpdatedAt,
		})
	}
	return items, nil
}

type profileStatRecord struct {
	Label string `gorm:"column:label"`
	Value string `gorm:"column:value"`
	Icon  string `gorm:"column:icon"`
}

func (r *Repo) Stats(ctx context.Context, userID string) ([]domain.ProfileStat, error) {
	var records []profileStatRecord
	if err := r.db.WithContext(ctx).Table("profile_stats").
		Select("label, value, icon").Where("user_id = ?", userID).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list profile stats: %w", err)
	}

	stats := make([]domain.ProfileStat, 0, len(records))
	for _, record := range records {
		stats = append(stats, domain.ProfileStat{Label: record.Label, Value: record.Value, Icon: record.Icon})
	}
	return stats, nil
}

type genreAffinityRecord struct {
	Genre string `gorm:"column:genre"`
	Pct   int    `gorm:"column:pct"`
	Color string `gorm:"column:color"`
}

func (r *Repo) GenreAffinities(ctx context.Context, userID string) ([]domain.GenreAffinity, error) {
	var records []genreAffinityRecord
	if err := r.db.WithContext(ctx).Table("genre_affinities").
		Select("genre, pct, color").Where("user_id = ?", userID).Order("pct DESC").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list genre affinities: %w", err)
	}

	affinities := make([]domain.GenreAffinity, 0, len(records))
	for _, record := range records {
		affinities = append(affinities, domain.GenreAffinity{
			Genre: record.Genre, Pct: record.Pct, Color: record.Color,
		})
	}
	return affinities, nil
}

type achievementRecord struct {
	Label       string `gorm:"column:label"`
	Description string `gorm:"column:description"`
	Icon        string `gorm:"column:icon"`
	Color       string `gorm:"column:color"`
}

func (r *Repo) Achievements(ctx context.Context, userID string) ([]domain.Achievement, error) {
	var records []achievementRecord
	if err := r.db.WithContext(ctx).Table("achievements").
		Select("label, description, icon, color").Where("user_id = ?", userID).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list achievements: %w", err)
	}

	achievements := make([]domain.Achievement, 0, len(records))
	for _, record := range records {
		achievements = append(achievements, domain.Achievement{
			Label: record.Label, Desc: record.Description,
			Icon: record.Icon, Color: record.Color,
		})
	}
	return achievements, nil
}

type userSettingsRecord struct {
	DisplayName string `gorm:"column:display_name"`
	Email       string `gorm:"column:email"`
	Language    string `gorm:"column:language"`
	Country     string `gorm:"column:country"`
}

func (r *Repo) Settings(ctx context.Context, userID string) (*domain.UserSettings, error) {
	var record userSettingsRecord
	err := r.db.WithContext(ctx).Table("user_settings").
		Select("display_name, email, language, country").
		Where("user_id = ?", userID).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Same default as the column; nothing is stored until the user saves.
		return &domain.UserSettings{Language: "English"}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user settings: %w", err)
	}
	return &domain.UserSettings{
		DisplayName: record.DisplayName, Email: record.Email,
		Language: record.Language, Country: record.Country,
	}, nil
}

func (r *Repo) UpsertSettings(ctx context.Context, userID string, settings domain.UserSettings) error {
	record := struct {
		UserID      string `gorm:"column:user_id"`
		DisplayName string `gorm:"column:display_name"`
		Email       string `gorm:"column:email"`
		Language    string `gorm:"column:language"`
		Country     string `gorm:"column:country"`
	}{
		UserID: userID, DisplayName: settings.DisplayName, Email: settings.Email,
		Language: settings.Language, Country: settings.Country,
	}

	err := r.db.WithContext(ctx).Table("user_settings").
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"display_name", "email", "language", "country",
			}),
		}).
		Create(&record).Error
	if err != nil {
		return fmt.Errorf("upsert user settings: %w", err)
	}
	return nil
}
