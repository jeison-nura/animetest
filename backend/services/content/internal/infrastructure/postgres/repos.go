package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

type SourceRepo struct {
	db *gorm.DB
}

var _ app.SourceRepo = (*SourceRepo)(nil)

func NewSourceRepo(db *gorm.DB) *SourceRepo {
	return &SourceRepo{db: db}
}

type sourceRecord struct {
	ID          int64               `gorm:"column:id"`
	ProviderID  string              `gorm:"column:provider_id"`
	EntryID     int64               `gorm:"column:entry_id"`
	Kind        domain.SourceKind   `gorm:"column:kind"`
	Number      float64             `gorm:"column:number"`
	Title       *string             `gorm:"column:title"`
	Language    string              `gorm:"column:language"`
	Quality     *string             `gorm:"column:quality"`
	Format      domain.SourceFormat `gorm:"column:format"`
	ExternalURL *string             `gorm:"column:external_url"`
	Status      domain.SourceStatus `gorm:"column:status"`
	CreatedAt   time.Time           `gorm:"column:created_at"`

	ReviewStatus domain.ReviewStatus `gorm:"column:review_status"`
	ReviewReason *string             `gorm:"column:review_reason"`
	ProviderName *string             `gorm:"column:provider_name"`
}

// sourceColumns selects a source as s; provider_name needs a join with providers as p.
const sourceColumns = "s.id, s.provider_id, s.entry_id, s.kind, s.number, s.title, s.language, s.quality, " +
	"s.format, s.external_url, s.status, s.created_at, s.review_status, s.review_reason"

func (r sourceRecord) domain() *domain.Source {
	return &domain.Source{
		ID: r.ID, ProviderID: r.ProviderID, EntryID: r.EntryID,
		Kind: r.Kind, Number: r.Number, Title: stringValue(r.Title),
		Language: r.Language, Quality: stringValue(r.Quality),
		Format: r.Format, ExternalURL: stringValue(r.ExternalURL),
		Status: r.Status, CreatedAt: r.CreatedAt,
		ReviewStatus: r.ReviewStatus, ProviderName: stringValue(r.ProviderName),
	}
}

func (r *SourceRepo) Insert(ctx context.Context, source *domain.Source) error {
	const query = `
		INSERT INTO sources (provider_id, entry_id, kind, number, title, language, quality, format, external_url, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id, created_at`

	var generated struct {
		ID        int64     `gorm:"column:id"`
		CreatedAt time.Time `gorm:"column:created_at"`
	}
	err := r.db.WithContext(ctx).Raw(query,
		source.ProviderID, source.EntryID, source.Kind, source.Number,
		source.Title, source.Language, source.Quality, source.Format,
		source.ExternalURL, source.Status,
	).Scan(&generated).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrDuplicateSource
		}
		return fmt.Errorf("insert source: %w", err)
	}
	source.ID = generated.ID
	source.CreatedAt = generated.CreatedAt
	return nil
}

func (r *SourceRepo) GetByID(ctx context.Context, id int64) (*domain.Source, error) {
	var record sourceRecord
	err := r.db.WithContext(ctx).Table("sources AS s").Select(sourceColumns).
		Where("s.id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get source %d: %w", id, err)
	}
	return record.domain(), nil
}

func (r *SourceRepo) ListByEntry(ctx context.Context, entryID int64, kind domain.SourceKind, number float64) ([]*domain.Source, error) {
	var records []sourceRecord
	err := r.db.WithContext(ctx).Table("sources AS s").
		Select(sourceColumns+", p.name AS provider_name").
		Joins("JOIN providers p ON p.slug = s.provider_id AND p.status = 'active'").
		Where("s.entry_id = ? AND s.kind = ? AND s.number = ? AND s.status = ? AND s.review_status = ?",
			entryID, kind, number, domain.StatusReady, domain.ReviewApproved).
		Order("lower(p.name), s.id").
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list sources for entry %d: %w", entryID, err)
	}

	sources := make([]*domain.Source, 0, len(records))
	for _, record := range records {
		sources = append(sources, record.domain())
	}
	return sources, nil
}

func (r *SourceRepo) SetStatus(ctx context.Context, id int64, status domain.SourceStatus) error {
	err := r.db.WithContext(ctx).Table("sources").Where("id = ?", id).
		Updates(map[string]any{
			"status":     status,
			"updated_at": gorm.Expr("now()"),
		}).Error
	if err != nil {
		return fmt.Errorf("set source %d status: %w", id, err)
	}
	return nil
}

// MarkReady stores source.ready in the same statement, once per source.
func (r *SourceRepo) MarkReady(ctx context.Context, id int64, playlistKey string) error {
	const query = `
		WITH ready AS (
			UPDATE sources SET status = ?, playlist_key = COALESCE(NULLIF(?, ''), playlist_key), updated_at = now()
			WHERE id = ? AND status <> ?
			RETURNING id
		)
		INSERT INTO outbox (subject, payload) SELECT ?, jsonb_build_object('sourceId', id) FROM ready`

	err := r.db.WithContext(ctx).Exec(query,
		domain.StatusReady, playlistKey, id, domain.StatusReady, domain.EventSourceReady).Error
	if err != nil {
		return fmt.Errorf("set source %d ready: %w", id, err)
	}
	return nil
}

func (r *SourceRepo) ListForReview(ctx context.Context, status domain.ReviewStatus, limit int) ([]app.ReviewItem, error) {
	var records []sourceRecord
	err := r.db.WithContext(ctx).Table("sources AS s").
		Select(sourceColumns+", p.name AS provider_name").
		Joins("LEFT JOIN providers p ON p.slug = s.provider_id").
		Where("s.review_status = ?", status).
		Order("s.id").Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list sources to review: %w", err)
	}
	items := make([]app.ReviewItem, 0, len(records))
	for _, record := range records {
		source := record.domain()
		items = append(items, app.ReviewItem{
			Source: *source, ExternalURL: source.ExternalURL, ReviewReason: stringValue(record.ReviewReason),
		})
	}
	return items, nil
}

// A rejected source was never visible, so it changes nothing for viewers.
var visibilityEvents = map[domain.ReviewStatus]string{
	domain.ReviewApproved:  domain.EventSourceApproved,
	domain.ReviewTakenDown: domain.EventSourceTakenDown,
}

// version orders the events of one source: its row is locked while they are written.
const visibilityOutbox = `
	INSERT INTO outbox (subject, payload)
	SELECT ?, jsonb_build_object('sourceId', id, 'entryId', entry_id, 'kind', kind, 'number', number,
		'version', (extract(epoch FROM clock_timestamp()) * 1000000)::bigint)
	FROM sources WHERE id = ?`

func (r *SourceRepo) Review(ctx context.Context, id int64, to domain.ReviewStatus, adminID, reason string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Table("sources").Where("id = ? AND review_status IN ?", id, domain.ReviewFrom(to))
		if to == domain.ReviewApproved {
			// Only finished media that nothing is about to overwrite.
			query = query.Where("status = ?", domain.StatusReady).Where(
				"NOT EXISTS (SELECT 1 FROM upload_jobs j WHERE j.source_id = sources.id AND j.state IN ?)",
				[]string{"uploaded", "transcoding", "uploading"})
		}
		result := query.Updates(map[string]any{
			"review_status": to,
			"review_reason": gorm.Expr("NULLIF(?, '')", reason),
			"reviewed_by":   adminID,
			"reviewed_at":   gorm.Expr("now()"),
			"updated_at":    gorm.Expr("now()"),
		})
		if result.Error != nil {
			return fmt.Errorf("review source %d: %w", id, result.Error)
		}
		if result.RowsAffected == 0 {
			var found int64
			if err := tx.Table("sources").Where("id = ?", id).Count(&found).Error; err != nil {
				return fmt.Errorf("review source %d: %w", id, err)
			}
			if found == 0 {
				return domain.ErrNotFound
			}
			return domain.ErrInvalidTransition
		}
		if err := tx.Exec("INSERT INTO source_reviews (source_id, decision, admin_id, reason) VALUES (?, ?, ?, NULLIF(?, ''))",
			id, to, adminID, reason).Error; err != nil {
			return fmt.Errorf("record review of source %d: %w", id, err)
		}
		if subject, changes := visibilityEvents[to]; changes {
			if err := tx.Exec(visibilityOutbox, subject, id).Error; err != nil {
				return fmt.Errorf("record %s of source %d: %w", subject, id, err)
			}
		}
		return nil
	})
}

type chapterPageRecord struct {
	SourceID   int64  `gorm:"column:source_id"`
	PageNumber int    `gorm:"column:page_number"`
	ImageKey   string `gorm:"column:image_key"`
	Width      int    `gorm:"column:width"`
	Height     int    `gorm:"column:height"`
}

func (r *SourceRepo) ListReadyPages(ctx context.Context, sourceID int64) ([]app.PageInfo, error) {
	var records []chapterPageRecord
	err := r.db.WithContext(ctx).Table("chapter_pages").
		Select("page_number, image_key, COALESCE(width, 0) AS width, COALESCE(height, 0) AS height").
		Where("source_id = ?", sourceID).
		Order("page_number").
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("list pages for source %d: %w", sourceID, err)
	}

	pages := make([]app.PageInfo, 0, len(records))
	for _, record := range records {
		pages = append(pages, app.PageInfo{
			PageNumber: record.PageNumber, ImageKey: record.ImageKey,
			Width: record.Width, Height: record.Height,
		})
	}
	return pages, nil
}

func (r *SourceRepo) InsertPages(ctx context.Context, sourceID int64, pages []app.PageInfo) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM chapter_pages WHERE source_id = ?", sourceID).Error; err != nil {
			return fmt.Errorf("clear pages of source %d: %w", sourceID, err)
		}
		for _, page := range pages {
			record := chapterPageRecord{
				SourceID: sourceID, PageNumber: page.PageNumber,
				ImageKey: page.ImageKey, Width: page.Width, Height: page.Height,
			}
			if err := tx.Table("chapter_pages").
				Clauses(clause.OnConflict{
					Columns: []clause.Column{
						{Name: "source_id"},
						{Name: "page_number"},
					},
					DoUpdates: clause.AssignmentColumns([]string{"image_key", "width", "height"}),
				}).
				Create(&record).Error; err != nil {
				return fmt.Errorf("upsert page %d for source %d: %w", page.PageNumber, sourceID, err)
			}
		}
		return nil
	})
}

type ProviderRepo struct {
	db *gorm.DB
}

var _ app.ProviderRepo = (*ProviderRepo)(nil)

func NewProviderRepo(db *gorm.DB) *ProviderRepo {
	return &ProviderRepo{db: db}
}

type providerRecord struct {
	ID        string              `gorm:"column:id"`
	Slug      string              `gorm:"column:slug"`
	Name      string              `gorm:"column:name"`
	Kind      domain.ProviderKind `gorm:"column:kind"`
	OwnerID   *string             `gorm:"column:owner_user_id"`
	Status    string              `gorm:"column:status"`
	CreatedAt time.Time           `gorm:"column:created_at"`
}

func (r *ProviderRepo) GetBySlug(ctx context.Context, slug string) (*domain.Provider, error) {
	var record providerRecord
	err := r.db.WithContext(ctx).Table("providers").
		Select("id, slug, name, kind, owner_user_id, status, created_at").
		Where("slug = ?", slug).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrProviderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get provider by slug: %w", err)
	}
	return &domain.Provider{
		ID: record.ID, Slug: record.Slug, Name: record.Name,
		Kind: record.Kind, OwnerID: record.OwnerID, Status: record.Status,
		CreatedAt: record.CreatedAt,
	}, nil
}

func (r *ProviderRepo) Create(ctx context.Context, provider *domain.Provider) error {
	const query = `
		INSERT INTO providers (slug, name, kind, owner_user_id, status)
		VALUES (?, ?, ?, ?, ?)
		RETURNING id, created_at`

	var generated struct {
		ID        string    `gorm:"column:id"`
		CreatedAt time.Time `gorm:"column:created_at"`
	}
	err := r.db.WithContext(ctx).Raw(query,
		provider.Slug, provider.Name, provider.Kind, provider.OwnerID, provider.Status,
	).Scan(&generated).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrProviderExists
		}
		return fmt.Errorf("create provider: %w", err)
	}
	provider.ID = generated.ID
	provider.CreatedAt = generated.CreatedAt
	return nil
}

type JobRepo struct {
	db *gorm.DB
}

var _ app.JobRepo = (*JobRepo)(nil)

func NewJobRepo(db *gorm.DB) *JobRepo {
	return &JobRepo{db: db}
}

type uploadJobRecord struct {
	ID        string    `gorm:"column:id"`
	SourceID  int64     `gorm:"column:source_id"`
	State     string    `gorm:"column:state"`
	Progress  int       `gorm:"column:progress"`
	Error     *string   `gorm:"column:error"`
	ObjectKey string    `gorm:"column:object_key"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (r *JobRepo) Insert(ctx context.Context, job *domain.UploadJob) error {
	const query = `
		INSERT INTO upload_jobs (source_id, state, object_key)
		VALUES (?, ?, ?)
		RETURNING id, created_at, updated_at`

	var generated struct {
		ID        string    `gorm:"column:id"`
		CreatedAt time.Time `gorm:"column:created_at"`
		UpdatedAt time.Time `gorm:"column:updated_at"`
	}
	err := r.db.WithContext(ctx).Raw(query, job.SourceID, job.State, job.ObjectKey).Scan(&generated).Error
	if err != nil {
		return fmt.Errorf("insert upload job: %w", err)
	}
	job.ID = generated.ID
	job.CreatedAt = generated.CreatedAt
	job.UpdatedAt = generated.UpdatedAt
	return nil
}

func (r *JobRepo) GetByID(ctx context.Context, id string) (*domain.UploadJob, error) {
	var record uploadJobRecord
	err := r.db.WithContext(ctx).Table("upload_jobs").
		Select("id, source_id, state, progress, error, object_key, created_at, updated_at").
		Where("id = ?", id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrJobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get upload job %s: %w", id, err)
	}
	return &domain.UploadJob{
		ID: record.ID, SourceID: record.SourceID, State: record.State,
		Progress: record.Progress, Error: record.Error, ObjectKey: record.ObjectKey,
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
	}, nil
}

// jobStatesBefore lists what each state may replace. "completed" may replace anything.
var jobStatesBefore = map[string][]string{
	"uploaded":    {"pending_upload"},
	"transcoding": {"pending_upload", "uploaded", "transcoding", "uploading"},
	"uploading":   {"pending_upload", "uploaded", "transcoding", "uploading"},
	"failed":      {"pending_upload", "uploaded", "transcoding", "uploading", "failed"},
}

func (r *JobRepo) SetState(ctx context.Context, id, state string, progress int, errMsg string) error {
	query := r.db.WithContext(ctx).Table("upload_jobs").Where("id = ?", id)
	// Events arrive late or twice; a job never goes back. Ignored updates are not errors.
	if from, limited := jobStatesBefore[state]; limited {
		query = query.Where("state IN ?", from)
	}
	err := query.
		Updates(map[string]any{
			"state":      state,
			"progress":   progress,
			"error":      gorm.Expr("NULLIF(?, '')", errMsg),
			"updated_at": gorm.Expr("now()"),
		}).Error
	if err != nil {
		return fmt.Errorf("update upload job %s: %w", id, err)
	}
	return nil
}

// QueueTranscode moves a job to uploaded and stores its request in one statement,
// so a job is queued exactly once.
func (r *JobRepo) QueueTranscode(ctx context.Context, id, bucket string) error {
	const query = `
		WITH queued AS (
			UPDATE upload_jobs SET state = 'uploaded', progress = 0, updated_at = now()
			WHERE id = ? AND state = 'pending_upload'
			RETURNING id, source_id, object_key
		)
		INSERT INTO outbox (subject, payload)
		SELECT ?, jsonb_build_object('jobId', id, 'sourceId', source_id, 'bucket', ?::text, 'key', object_key)
		FROM queued`

	if err := r.db.WithContext(ctx).Exec(query, id, domain.EventTranscodeRequested, bucket).Error; err != nil {
		return fmt.Errorf("queue transcode of job %s: %w", id, err)
	}
	return nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
