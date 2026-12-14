package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"mnglib/content/internal/domain"
)

// ── Puertos (interfaces que los adaptadores implementan) ──────────────

var SupportedStorageProviders = []string{"s3", "minio", "gcs"}

// IsSupportedStorageProvider reports whether the given provider has an adapter.
func IsSupportedStorageProvider(provider string) bool {
	provider = strings.ToLower(provider)
	for _, supported := range SupportedStorageProviders {
		if provider == supported {
			return true
		}
	}
	return false
}

type Service struct {
	sources   SourceRepo
	providers ProviderRepo
	jobs      JobRepo
	storage   ObjectStore
	events    EventPublisher
	roles     RoleAuthorizer
	cfg       Config
	logger    *slog.Logger
	now       func() time.Time
}

func NewService(
	sources SourceRepo,
	providers ProviderRepo,
	jobs JobRepo,
	storage ObjectStore,
	events EventPublisher,
	roles RoleAuthorizer,
	cfg Config,
	logger *slog.Logger,
) *Service {
	return &Service{
		sources:   sources,
		providers: providers,
		jobs:      jobs,
		storage:   storage,
		events:    events,
		roles:     roles,
		cfg:       cfg,
		logger:    logger,
		now:       time.Now,
	}
}

// ListSourcesByEntry returns what viewers may choose from, ordered by provider name.
func (s *Service) ListSourcesByEntry(ctx context.Context, entryID int64, kind domain.SourceKind, number float64) ([]*domain.Source, error) {
	found, err := s.sources.ListByEntry(ctx, entryID, kind, number)
	if err != nil {
		return nil, err
	}
	visible := make([]*domain.Source, 0, len(found))
	for _, source := range found {
		if source.Visible() {
			visible = append(visible, source)
		}
	}
	return visible, nil
}

// Ownership protects publisher writes, not viewer grants.
func (s *Service) isSourceOwner(ctx context.Context, source *domain.Source, userID string) bool {
	if userID == "" {
		return false
	}
	provider, err := s.providers.GetBySlug(ctx, source.ProviderID)
	if err != nil {
		return false
	}
	return provider != nil && provider.OwnerID != nil && *provider.OwnerID == userID
}

// RegisterSource registra una fuente de un proveedor (scan/external).
// userID es el ID del usuario autenticado que la crea.
func (s *Service) RegisterSource(ctx context.Context, userID string, req RegisterSourceRequest) (*domain.Source, error) {
	if err := s.requirePublisher(ctx, userID); err != nil {
		return nil, err
	}
	provider, err := s.providers.GetBySlug(ctx, req.ProviderSlug)
	if err != nil {
		if errors.Is(err, domain.ErrProviderNotFound) {
			return nil, domain.ErrProviderNotFound
		}
		s.logger.Error("provider lookup failed", "slug", req.ProviderSlug, "error", err)
		return nil, fmt.Errorf("provider lookup: %w", err)
	}
	if provider == nil || provider.OwnerID == nil || *provider.OwnerID != userID {
		return nil, domain.ErrNotFound
	}

	source := &domain.Source{
		ProviderID:  req.ProviderSlug,
		OwnerID:     &userID,
		EntryID:     req.EntryID,
		Kind:        req.Kind,
		Number:      req.Number,
		Title:       req.Title,
		Language:    req.Language,
		Quality:     req.Quality,
		Format:      req.Format,
		ExternalURL: req.ExternalURL,
		Status:      s.initialStatusFor(req.Format),
	}

	if err := s.sources.Insert(ctx, source); err != nil {
		return nil, err
	}

	return source, nil
}

// StartUpload crea el job de upload para un source interno y firma la URL de subida.
func (s *Service) StartUpload(ctx context.Context, userID string, req StartUploadRequest) (*UploadHandle, error) {
	if err := s.requirePublisher(ctx, userID); err != nil {
		return nil, err
	}
	source, err := s.sources.GetByID(ctx, req.SourceID)
	if err != nil {
		return nil, err
	}
	if source == nil || !s.isSourceOwner(ctx, source, userID) {
		return nil, domain.ErrNotFound
	}
	if source.Status != domain.StatusProcessing {
		return nil, domain.ErrInvalidTransition
	}

	if !acceptsUpload(source.Format, req.Filename) {
		return nil, fmt.Errorf("%w: chapters take a .zip or .cbz, videos a video file", domain.ErrInvalidUpload)
	}

	key := uploadKeyFor(source.ID, req.Filename)
	putURL, err := s.storage.PresignPut(ctx, key, 30*time.Minute)
	if err != nil {
		return nil, err
	}

	job := &domain.UploadJob{
		SourceID:  source.ID,
		State:     "pending_upload",
		ObjectKey: key,
	}
	if err := s.jobs.Insert(ctx, job); err != nil {
		return nil, err
	}

	return &UploadHandle{
		JobID:     job.ID,
		SourceID:  source.ID,
		UploadURL: putURL,
		Key:       key,
		ExpiresAt: s.now().Add(30 * time.Minute),
	}, nil
}

// CompleteUpload marca el upload recibido y publica el pedido de transcode.
// Requiere que el usuario sea dueño del source asociado al job.
func (s *Service) CompleteUpload(ctx context.Context, userID string, jobID string) (*domain.UploadJob, error) {
	if err := s.requirePublisher(ctx, userID); err != nil {
		return nil, err
	}
	job, err := s.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	source, err := s.sources.GetByID(ctx, job.SourceID)
	if err != nil {
		return nil, err
	}
	if !s.isSourceOwner(ctx, source, userID) {
		return nil, domain.ErrNotFound
	}

	// Si el job ya está en estado final, no volver a publicar (idempotencia)
	if job.State == "uploaded" || job.State == "transcoding" || job.State == "uploading" || job.State == "completed" || job.State == "failed" {
		return job, nil
	}

	// A second upload finishing later would replace media that was already reviewed.
	if source.Status != domain.StatusProcessing {
		return nil, domain.ErrInvalidTransition
	}

	// The presigned PUT cannot cap the size, so check before queueing.
	// shortcut: uploads never completed stay in the bucket; add a lifecycle rule on uploads/ before opening to publishers.
	size, err := s.storage.Size(ctx, job.ObjectKey)
	if err != nil {
		return nil, err
	}
	if size > s.cfg.MaxUploadBytes {
		if err := s.storage.Delete(ctx, job.ObjectKey); err != nil {
			s.logger.Error("delete oversized upload failed", "key", job.ObjectKey, "error", err)
		}
		return nil, fmt.Errorf("%w: file exceeds %d bytes", domain.ErrInvalidUpload, s.cfg.MaxUploadBytes)
	}

	// Publicar NATS primero; solo cambiar estado si la publicación tiene éxito
	if err := s.events.PublishTranscodeRequested(ctx, job.ID, source.ID, s.cfg.MediaBucket, job.ObjectKey); err != nil {
		return nil, err
	}

	if err := s.jobs.SetState(ctx, job.ID, "uploaded", 0, ""); err != nil {
		return nil, err
	}

	s.logger.Info("transcode requested", "jobId", job.ID, "sourceId", source.ID, "key", job.ObjectKey)
	job.State = "uploaded"
	return job, nil
}

func (s *Service) HandleTranscodeProgress(ctx context.Context, jobID string, sourceID int64, pct int) error {
	job, err := s.jobForEvent(ctx, jobID, sourceID)
	if err != nil {
		return err
	}

	state := "transcoding"
	if pct >= 100 {
		state = "uploading"
	}
	return s.jobs.SetState(ctx, job.ID, state, pct, "")
}

// GetJob devuelve el estado de un upload job.
// Requiere que el usuario sea dueño del source asociado al job.
func (s *Service) GetJob(ctx context.Context, userID string, jobID string) (*domain.UploadJob, error) {
	if err := s.requirePublisher(ctx, userID); err != nil {
		return nil, err
	}
	job, err := s.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	source, err := s.sources.GetByID(ctx, job.SourceID)
	if err != nil {
		return nil, err
	}
	if !s.isSourceOwner(ctx, source, userID) {
		return nil, domain.ErrNotFound
	}

	return job, nil
}

// HandleTranscodeCompleted marca el source como ready y notifica (worker → content).
func (s *Service) HandleTranscodeCompleted(ctx context.Context, jobID string, sourceID int64) error {
	job, err := s.jobForEvent(ctx, jobID, sourceID)
	if err != nil {
		return err
	}

	playlistKey := playlistKeyFor(sourceID, domain.FormatHLS)
	if err := s.sources.SetReadyWithPlaylist(ctx, sourceID, playlistKey); err != nil {
		return err
	}

	if err := s.jobs.SetState(ctx, job.ID, "completed", 100, ""); err != nil {
		return err
	}

	return s.events.PublishSourceReady(ctx, sourceID)
}

func (s *Service) HandleTranscodeFailed(ctx context.Context, jobID string, sourceID int64, message string) error {
	job, err := s.jobForEvent(ctx, jobID, sourceID)
	if err != nil {
		return err
	}
	if job.State == "completed" {
		return nil // a redelivery failed after the media was already published
	}

	if err := s.sources.SetStatus(ctx, job.SourceID, domain.StatusFailed); err != nil {
		return err
	}
	return s.jobs.SetState(ctx, job.ID, "failed", job.Progress, message)
}

func (s *Service) jobForEvent(ctx context.Context, jobID string, sourceID int64) (*domain.UploadJob, error) {
	job, err := s.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.SourceID != sourceID {
		return nil, domain.ErrJobNotFound
	}
	return job, nil
}

// HandleChapterProcessed stores the pages and marks the chapter ready (worker → content).
func (s *Service) HandleChapterProcessed(ctx context.Context, jobID string, sourceID int64, pages []PageInfo) error {
	job, err := s.jobForEvent(ctx, jobID, sourceID)
	if err != nil {
		return err
	}
	if err := s.sources.InsertPages(ctx, sourceID, pages); err != nil {
		return err
	}
	if err := s.sources.SetStatus(ctx, sourceID, domain.StatusReady); err != nil {
		return err
	}
	if err := s.jobs.SetState(ctx, job.ID, "completed", 100, ""); err != nil {
		return err
	}
	return s.events.PublishSourceReady(ctx, sourceID)
}

// CreateProvider da de alta un proveedor (publisher onboarding).
// userID es el ID del usuario autenticado que lo crea y se almacena como OwnerID.
func (s *Service) CreateProvider(ctx context.Context, userID, slug, name string, kind domain.ProviderKind) (*domain.Provider, error) {
	if err := s.requirePublisher(ctx, userID); err != nil {
		return nil, err
	}
	if kind == "" {
		kind = domain.ProviderScan
	}

	provider := &domain.Provider{
		Slug:    slug,
		Name:    name,
		Kind:    kind,
		Status:  "active",
		OwnerID: &userID,
	}

	if err := s.providers.Create(ctx, provider); err != nil {
		return nil, err
	}

	return provider, nil
}

func (s *Service) requirePublisher(ctx context.Context, userID string) error {
	if userID == "" || s.roles == nil {
		return domain.ErrNotFound
	}
	allowed, err := s.roles.HasRole(ctx, userID, RolePublisher)
	if err != nil {
		return fmt.Errorf("verify publisher role: %w", err)
	}
	if !allowed {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Service) initialStatusFor(format domain.SourceFormat) domain.SourceStatus {
	if format == domain.FormatLink {
		return domain.StatusReady
	}
	return domain.StatusProcessing
}

// ── DTOs de salida ────────────────────────────────────────────────────
