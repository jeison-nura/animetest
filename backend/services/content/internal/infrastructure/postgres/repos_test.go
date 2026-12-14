package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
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

func TestListByEntryReturnsReadySourcesInProviderOrder(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewSourceRepo(db)
	createdAt := time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)

	query := `SELECT id, provider_id, entry_id, kind, number, title, language, quality, format, external_url, status, created_at FROM "sources" WHERE entry_id = $1 AND kind = $2 AND number = $3 AND status IN ($4,$5) ORDER BY CASE WHEN provider_id = 'mnglib' THEN 0 ELSE 1 END, provider_id`
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(int64(17), domain.KindEpisode, float64(12), domain.StatusReady, domain.StatusProcessing).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "provider_id", "entry_id", "kind", "number", "title", "language",
			"quality", "format", "external_url", "status", "created_at",
		}).
			AddRow(int64(1), "mnglib", int64(17), "episode", 12.0, "Episode 12", "es",
				"1080p", "hls", nil, "ready", createdAt).
			AddRow(int64(2), "scan-a", int64(17), "episode", 12.0, nil, "es",
				nil, "link", "https://example.test/12", "ready", createdAt))

	sources, err := repo.ListByEntry(context.Background(), 17, domain.KindEpisode, 12)
	if err != nil {
		t.Fatalf("ListByEntry() error = %v", err)
	}
	if len(sources) != 2 || sources[0].ProviderID != "mnglib" || sources[1].ProviderID != "scan-a" {
		t.Fatalf("ListByEntry() provider order = %#v, want mnglib before scan-a", sources)
	}
	if sources[1].Title != "" || sources[1].Quality != "" || sources[1].ExternalURL != "https://example.test/12" {
		t.Fatalf("ListByEntry() nullable values = %#v, want empty title/quality and external URL", sources[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestInsertSourceMapsGeneratedFields(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewSourceRepo(db)
	createdAt := time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)
	source := &domain.Source{
		ProviderID: "provider-a", EntryID: 17, Kind: domain.KindEpisode,
		Number: 12, Title: "Episode 12", Language: "es", Quality: "1080p",
		Format: domain.FormatHLS, ExternalURL: "", Status: domain.StatusProcessing,
	}

	mock.ExpectQuery(`(?s)INSERT INTO sources .*RETURNING id, created_at`).
		WithArgs(source.ProviderID, source.EntryID, source.Kind, source.Number,
			source.Title, source.Language, source.Quality, source.Format,
			source.ExternalURL, source.Status).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(int64(31), createdAt))

	if err := repo.Insert(context.Background(), source); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	if source.ID != 31 || !source.CreatedAt.Equal(createdAt) {
		t.Fatalf("Insert() generated fields = id %d, created %s", source.ID, source.CreatedAt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestInsertSourceMapsUniqueViolation(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewSourceRepo(db)
	source := &domain.Source{ProviderID: "provider-a", EntryID: 17}

	mock.ExpectQuery(`(?s)INSERT INTO sources .*RETURNING id, created_at`).
		WithArgs(source.ProviderID, source.EntryID, source.Kind, source.Number,
			source.Title, source.Language, source.Quality, source.Format,
			source.ExternalURL, source.Status).
		WillReturnError(&pgconn.PgError{Code: "23505"})

	err := repo.Insert(context.Background(), source)
	if !errors.Is(err, domain.ErrDuplicateSource) {
		t.Fatalf("Insert() error = %v, want ErrDuplicateSource", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestProviderGetBySlugMapsOwner(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewProviderRepo(db)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, slug, name, kind, owner_user_id, status, created_at FROM "providers" WHERE slug = $1 LIMIT $2`)).
		WithArgs("scan-a", 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "slug", "name", "kind", "owner_user_id", "status", "created_at",
		}).AddRow("f20b681d-2b6e-4d18-8f45-60bdd35c720a", "scan-a", "Scan A", "scan", "publisher-1", "active",
			time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)))

	provider, err := repo.GetBySlug(context.Background(), "scan-a")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}
	if provider.Slug != "scan-a" || provider.OwnerID == nil || *provider.OwnerID != "publisher-1" {
		t.Fatalf("GetBySlug() = %#v, want owner publisher-1", provider)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestJobRepositoryPersistsAndMapsUploadState(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewJobRepo(db)
	createdAt := time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	job := &domain.UploadJob{SourceID: 31, State: "pending_upload", ObjectKey: "uploads/31/input.mp4"}

	mock.ExpectQuery(`(?s)INSERT INTO upload_jobs .*RETURNING id, created_at, updated_at`).
		WithArgs(job.SourceID, job.State, job.ObjectKey).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
			AddRow("f20b681d-2b6e-4d18-8f45-60bdd35c720a", createdAt, updatedAt))
	if err := repo.Insert(context.Background(), job); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	if job.ID == "" || !job.CreatedAt.Equal(createdAt) || !job.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("Insert() job fields = %#v, want generated ID and timestamps", job)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, source_id, state, progress, error, object_key, created_at, updated_at FROM "upload_jobs" WHERE id = $1 LIMIT $2`)).
		WithArgs(job.ID, 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "source_id", "state", "progress", "error", "object_key", "created_at", "updated_at",
		}).AddRow(job.ID, int64(31), "transcoding", 50, "temporary warning", job.ObjectKey, createdAt, updatedAt))
	loaded, err := repo.GetByID(context.Background(), job.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if loaded.Progress != 50 || loaded.Error == nil || *loaded.Error != "temporary warning" {
		t.Fatalf("GetByID() = %#v, want progress and error mapped", loaded)
	}

	updateQuery := `UPDATE "upload_jobs" SET "error"=NULLIF($1, ''),"progress"=$2,"state"=$3,"updated_at"=now() WHERE id = $4`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(updateQuery)).
		WithArgs("", 100, "completed", job.ID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.SetState(context.Background(), job.ID, "completed", 100, ""); err != nil {
		t.Fatalf("SetState() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestInsertPagesUpsertsAllPagesInOneTransaction(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewSourceRepo(db)

	query := `INSERT INTO "chapter_pages" ("source_id","page_number","image_key","width","height") VALUES ($1,$2,$3,$4,$5) ON CONFLICT ("source_id","page_number") DO UPDATE SET "image_key"="excluded"."image_key","width"="excluded"."width","height"="excluded"."height"`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs(int64(9), 1, "chapter/1.webp", 800, 1200).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs(int64(9), 2, "chapter/2.webp", 800, 1200).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.InsertPages(context.Background(), 9, []app.PageInfo{
		{PageNumber: 1, ImageKey: "chapter/1.webp", Width: 800, Height: 1200},
		{PageNumber: 2, ImageKey: "chapter/2.webp", Width: 800, Height: 1200},
	})
	if err != nil {
		t.Fatalf("InsertPages() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestInsertPagesRollsBackWhenPageWriteFails(t *testing.T) {
	db, mock := newMockGORM(t)
	repo := NewSourceRepo(db)

	query := `INSERT INTO "chapter_pages" ("source_id","page_number","image_key","width","height") VALUES ($1,$2,$3,$4,$5) ON CONFLICT ("source_id","page_number") DO UPDATE SET "image_key"="excluded"."image_key","width"="excluded"."width","height"="excluded"."height"`
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs(int64(9), 1, "chapter/1.webp", 800, 1200).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(query)).
		WithArgs(int64(9), 2, "chapter/2.webp", 800, 1200).
		WillReturnError(errors.New("database write failed"))
	mock.ExpectRollback()

	err := repo.InsertPages(context.Background(), 9, []app.PageInfo{
		{PageNumber: 1, ImageKey: "chapter/1.webp", Width: 800, Height: 1200},
		{PageNumber: 2, ImageKey: "chapter/2.webp", Width: 800, Height: 1200},
	})
	if err == nil {
		t.Fatal("InsertPages() error = nil, want write error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
