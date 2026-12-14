package postgres

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mnglib/activity/internal/domain"
)

func newMockGORM(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	db, err := gorm.Open(gormpostgres.New(gormpostgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open GORM database: %v", err)
	}

	return db, mock
}

func TestListAnimeQueriesByUserAndMapsDomainEntries(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewRepo(db)

	query := `SELECT catalog_id, status FROM "user_lists" WHERE user_id = $1 AND kind = $2 ORDER BY updated_at DESC`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs("user-1", "anime").
		WillReturnRows(sqlmock.NewRows([]string{"catalog_id", "status"}).
			AddRow(int64(42), "inProgress"))

	entries, err := repo.ListAnime(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("ListAnime() error = %v", err)
	}
	if len(entries) != 1 || entries[0].CatalogID != 42 || entries[0].Kind != "anime" || entries[0].Status != "inProgress" {
		t.Fatalf("ListAnime() = %#v, want one anime entry with catalog ID 42", entries)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestUpsertListStatusUsesParameterizedConflictUpdate(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewRepo(db)

	query := `INSERT INTO "user_lists" ("user_id","catalog_id","kind","status") VALUES ($1,$2,$3,$4) ON CONFLICT ("user_id","catalog_id") DO UPDATE SET "status"=$5,"updated_at"=now()`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs("user-1' OR TRUE --", int64(42), "anime", domain.StatusCompleted, domain.StatusCompleted).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.UpsertListStatus(context.Background(), "user-1' OR TRUE --", 42, "anime", domain.StatusCompleted)
	if err != nil {
		t.Fatalf("UpsertListStatus() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestReadRepositoriesMapPersistenceRecords(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewRepo(db)

	createdAt := time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, title, ep, rating, color, to_char(created_at, 'YYYY-MM-DD HH24:MI') AS date FROM "activity_items" WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`)).
		WithArgs("user-1", 5).
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "ep", "rating", "color", "date"}).
			AddRow(int64(8), "Frieren", "ep 1", 9, "violet", "2026-11-25 12:30"))
	items, err := repo.RecentActivity(context.Background(), "user-1", 5)
	if err != nil {
		t.Fatalf("RecentActivity() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != 8 || items[0].Date != "2026-11-25 12:30" {
		t.Fatalf("RecentActivity() = %#v, want mapped activity item", items)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT catalog_id, episode, progress, provider, updated_at FROM "progress" WHERE user_id = $1 AND progress > 0 ORDER BY updated_at DESC LIMIT $2`)).
		WithArgs("user-1", 20).
		WillReturnRows(sqlmock.NewRows([]string{"catalog_id", "episode", "progress", "provider", "updated_at"}).
			AddRow(int64(42), "12", 65, "provider-a", createdAt))
	watching, err := repo.ContinueWatching(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("ContinueWatching() error = %v", err)
	}
	if len(watching) != 1 || watching[0].CatalogID != 42 || !watching[0].UpdatedAt.Equal(createdAt) {
		t.Fatalf("ContinueWatching() = %#v, want mapped watch progress", watching)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT label, value, icon FROM "profile_stats" WHERE user_id = $1`)).
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"label", "value", "icon"}).AddRow("Anime", "12", "tv"))
	stats, err := repo.Stats(context.Background(), "user-1")
	if err != nil || len(stats) != 1 || stats[0].Value != "12" {
		t.Fatalf("Stats() = %#v, error = %v", stats, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT genre, pct, color FROM "genre_affinities" WHERE user_id = $1 ORDER BY pct DESC`)).
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"genre", "pct", "color"}).AddRow("Fantasy", 80, "blue"))
	affinities, err := repo.GenreAffinities(context.Background(), "user-1")
	if err != nil || len(affinities) != 1 || affinities[0].Genre != "Fantasy" {
		t.Fatalf("GenreAffinities() = %#v, error = %v", affinities, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT label, description, icon, color FROM "achievements" WHERE user_id = $1`)).
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"label", "description", "icon", "color"}).
			AddRow("Binger", "Finished a season", "trophy", "gold"))
	achievements, err := repo.Achievements(context.Background(), "user-1")
	if err != nil || len(achievements) != 1 || achievements[0].Desc != "Finished a season" {
		t.Fatalf("Achievements() = %#v, error = %v", achievements, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT display_name, email, language, country FROM "user_settings" WHERE user_id = $1 LIMIT $2`)).
		WithArgs("user-1", 1).
		WillReturnRows(sqlmock.NewRows([]string{"display_name", "email", "language", "country"}).
			AddRow("Nura", "nura@example.test", "es", "MX"))
	settings, err := repo.Settings(context.Background(), "user-1")
	if err != nil || settings.DisplayName != "Nura" || settings.Language != "es" {
		t.Fatalf("Settings() = %#v, error = %v", settings, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestUpsertProgressPreservesProvidedTimestamp(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewRepo(db)
	updatedAt := time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)

	query := `INSERT INTO "progress" ("user_id","catalog_id","episode","progress","provider","updated_at") VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT ("user_id","catalog_id") DO UPDATE SET "episode"=$7,"progress"=$8,"provider"=$9,"updated_at"=$10`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs("user-1", int64(42), "12", 65, "provider-a", updatedAt, "12", 65, "provider-a", updatedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.UpsertProgress(context.Background(), "user-1", domain.Progress{
		CatalogID: 42, Episode: "12", Progress: 65, Provider: "provider-a", UpdatedAt: updatedAt,
	})
	if err != nil {
		t.Fatalf("UpsertProgress() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSettingsReturnsDefaultsForANewUser(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewRepo(db)
	mock.ExpectQuery(regexp.QuoteMeta(`FROM "user_settings" WHERE user_id = $1`)).
		WillReturnRows(sqlmock.NewRows([]string{"display_name", "email", "language", "country"}))

	settings, err := repo.Settings(context.Background(), "new-user")
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}
	if *settings != (domain.UserSettings{Language: "English"}) {
		t.Fatalf("Settings() = %#v, want defaults", settings)
	}
}
