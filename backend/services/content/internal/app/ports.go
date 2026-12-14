package app

import (
	"context"
	"time"

	"mnglib/content/internal/domain"
)

// SourceRepo, ProviderRepo and JobRepo are persistence ports consumed by the
// application layer and implemented by infrastructure adapters.
type SourceRepo interface {
	Insert(ctx context.Context, source *domain.Source) error
	GetByID(ctx context.Context, id int64) (*domain.Source, error)
	ListByEntry(ctx context.Context, entryID int64, kind domain.SourceKind, number float64) ([]*domain.Source, error)
	SetStatus(ctx context.Context, id int64, status domain.SourceStatus) error
	SetReadyWithPlaylist(ctx context.Context, id int64, playlistKey string) error
	ListReadyPages(ctx context.Context, sourceID int64) ([]PageInfo, error)
	InsertPages(ctx context.Context, sourceID int64, pages []PageInfo) error
	ListForReview(ctx context.Context, status domain.ReviewStatus, limit int) ([]ReviewItem, error)
	// Review fails with domain.ErrInvalidTransition when the current state does
	// not allow it; approval also needs finished media with no upload running.
	Review(ctx context.Context, id int64, to domain.ReviewStatus, adminID, reason string) error
}

type ProviderRepo interface {
	GetBySlug(ctx context.Context, slug string) (*domain.Provider, error)
	Create(ctx context.Context, provider *domain.Provider) error
}

type JobRepo interface {
	Insert(ctx context.Context, job *domain.UploadJob) error
	GetByID(ctx context.Context, id string) (*domain.UploadJob, error)
	SetState(ctx context.Context, id, state string, progress int, errMsg string) error
}

type ObjectStore interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Read returns a small object whole; domain.ErrNotFound when it does not exist.
	Read(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	// Download fails with domain.ErrInvalidUpload before writing more than maxBytes.
	Download(ctx context.Context, key, destPath string, maxBytes int64) error
	Upload(ctx context.Context, key, srcPath string) error
	// Size returns domain.ErrInvalidUpload when the object does not exist.
	Size(ctx context.Context, key string) (int64, error)
	Delete(ctx context.Context, key string) error
}

type EventPublisher interface {
	PublishTranscodeRequested(ctx context.Context, jobID string, sourceID int64, bucket, key string) error
	PublishTranscodeProgress(ctx context.Context, jobID string, sourceID int64, pct int) error
	PublishTranscodeCompleted(ctx context.Context, jobID string, sourceID int64) error
	PublishTranscodeFailed(ctx context.Context, jobID string, sourceID int64, message string) error
	PublishSourceReady(ctx context.Context, sourceID int64) error
	PublishSourceTakenDown(ctx context.Context, sourceID int64) error
}

type PageInfo struct {
	PageNumber int
	ImageKey   string
	Width      int
	Height     int
}
