package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

// ContentService is the port the handler depends on.
type ContentService interface {
	ListSourcesByEntry(ctx context.Context, entryID int64, kind domain.SourceKind, number float64) ([]*domain.Source, error)
	GetStreamHandle(ctx context.Context, userID string, sourceID int64) (*app.StreamHandle, error)
	GetPlaylist(ctx context.Context, userID string, sourceID int64, name string) ([]byte, error)
	GetSignedPages(ctx context.Context, userID string, sourceID int64) ([]app.SignedPage, error)
	RegisterSource(ctx context.Context, userID string, req app.RegisterSourceRequest) (*domain.Source, error)
	StartUpload(ctx context.Context, userID string, req app.StartUploadRequest) (*app.UploadHandle, error)
	CompleteUpload(ctx context.Context, userID string, jobID string) (*domain.UploadJob, error)
	GetJob(ctx context.Context, userID string, jobID string) (*domain.UploadJob, error)
	CreateProvider(ctx context.Context, userID, slug, name string, kind domain.ProviderKind) (*domain.Provider, error)
	ListForReview(ctx context.Context, userID string, status domain.ReviewStatus) ([]app.ReviewItem, error)
	Moderate(ctx context.Context, userID string, sourceID int64, to domain.ReviewStatus, reason string) error
}

type Handler struct {
	service ContentService
}

func NewHandler(service ContentService) *Handler {
	return &Handler{service: service}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrProviderNotFound), errors.Is(err, domain.ErrJobNotFound):
		writeJSON(w, http.StatusNotFound, errorBody("not_found", err.Error()))
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, errorBody("forbidden", err.Error()))
	case errors.Is(err, domain.ErrReasonRequired):
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("validation_failed", err.Error()))
	case errors.Is(err, domain.ErrInvalidTransition):
		writeJSON(w, http.StatusConflict, errorBody("invalid_state", err.Error()))
	case errors.Is(err, domain.ErrSourceNotReady):
		writeJSON(w, http.StatusConflict, errorBody("not_ready", err.Error()))
	case errors.Is(err, domain.ErrProviderExists):
		writeJSON(w, http.StatusConflict, errorBody("duplicate_provider", err.Error()))
	case errors.Is(err, domain.ErrDuplicateSource):
		writeJSON(w, http.StatusConflict, errorBody("duplicate_source", err.Error()))
	case errors.Is(err, domain.ErrInvalidUpload):
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("invalid_upload", err.Error()))
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody("internal", "unexpected error"))
	}
}

func errorBody(code, message string) map[string]any {
	return map[string]any{
		"error": map[string]string{"code": code, "message": message},
	}
}

// GET /sources/entry/{entryId}?kind=episode&number=12
func (h *Handler) ListSources(w http.ResponseWriter, r *http.Request) {
	entryID, err := strconv.ParseInt(r.PathValue("entryId"), 10, 64)
	if err != nil || entryID <= 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_entry", "entryId must be a positive integer"))
		return
	}

	kind := domain.SourceKind(r.URL.Query().Get("kind"))
	if kind != domain.KindEpisode && kind != domain.KindChapter {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_kind", "kind must be episode or chapter"))
		return
	}

	number, err := strconv.ParseFloat(r.URL.Query().Get("number"), 64)
	if err != nil || number <= 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_number", "number must be a positive number (e.g. 12 or 12.5)"))
		return
	}

	sources, err := h.service.ListSourcesByEntry(r.Context(), entryID, kind, number)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, sources)
}

// userIDFromRequest extrae el ID de usuario autenticado del header X-User-Id
// inyectado por el gateway. Devuelve cadena vacía si no hay usuario autenticado.
func userIDFromRequest(r *http.Request) string {
	return r.Header.Get("X-User-Id")
}

// GET /sources/{id}/stream
func (h *Handler) GetStream(w http.ResponseWriter, r *http.Request) {
	sourceID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_source", "invalid source id"))
		return
	}

	userID := userIDFromRequest(r)
	handle, err := h.service.GetStreamHandle(r.Context(), userID, sourceID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, handle)
}

// GET /sources/media/{id}/hls/{name}
func (h *Handler) GetPlaylist(w http.ResponseWriter, r *http.Request) {
	sourceID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeDomainError(w, domain.ErrNotFound)
		return
	}
	playlist, err := h.service.GetPlaylist(r.Context(), userIDFromRequest(r), sourceID, r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store") // it carries signed URLs
	w.Write(playlist)
}

// GET /sources/{id}/pages
func (h *Handler) GetPages(w http.ResponseWriter, r *http.Request) {
	sourceID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_source", "invalid source id"))
		return
	}

	userID := userIDFromRequest(r)
	pages, err := h.service.GetSignedPages(r.Context(), userID, sourceID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, pages)
}

// POST /provider/sources — registro de fuentes (scan/external/internal)
func (h *Handler) RegisterSource(w http.ResponseWriter, r *http.Request) {
	var req app.RegisterSourceRequest
	if !decodeJSON(w, r, &req) || !validSource(req) {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("validation_failed",
			"providerSlug, entryId, kind, number, language and format are required; externalUrl must be https"))
		return
	}

	userID := userIDFromRequest(r)
	source, err := h.service.RegisterSource(r.Context(), userID, req)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, source)
}

// POST /uploads — inicia upload: firma PUT y devuelve instrucciones
func (h *Handler) StartUpload(w http.ResponseWriter, r *http.Request) {
	var req app.StartUploadRequest
	if !decodeJSON(w, r, &req) || req.SourceID <= 0 || !validFilename(req.Filename) {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("invalid_upload", "sourceId and filename are required"))
		return
	}

	userID := userIDFromRequest(r)
	handle, err := h.service.StartUpload(r.Context(), userID, req)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, handle)
}

// POST /uploads/{jobId}/complete — el cliente avisa que ya subió (presigned PUT)
func (h *Handler) CompleteUpload(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobId")
	if !uuidPattern.MatchString(jobID) {
		writeDomainError(w, domain.ErrJobNotFound)
		return
	}

	userID := userIDFromRequest(r)
	job, err := h.service.CompleteUpload(r.Context(), userID, jobID)
	if err != nil {
		slog.Error("complete upload failed", "jobId", jobID, "error", err)
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"jobId":   job.ID,
		"state":   job.State,
		"message": "transcode queued",
	})
}

// GET /uploads/{jobId}
func (h *Handler) GetUploadStatus(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobId")
	if !uuidPattern.MatchString(jobID) {
		writeDomainError(w, domain.ErrJobNotFound)
		return
	}

	userID := userIDFromRequest(r)
	job, err := h.service.GetJob(r.Context(), userID, jobID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"jobId":    job.ID,
		"state":    job.State,
		"progress": job.Progress,
	})
}

// POST /providers — alta de proveedor (publisher onboarding)
func (h *Handler) CreateProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !decodeJSON(w, r, &req) || !validProvider(req.Slug, req.Name, domain.ProviderKind(req.Kind)) {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("validation_failed",
			"a lowercase slug, a name and a kind of scan or external are required"))
		return
	}

	userID := userIDFromRequest(r)
	provider, err := h.service.CreateProvider(r.Context(), userID, req.Slug, req.Name, domain.ProviderKind(req.Kind))
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, provider)
}
