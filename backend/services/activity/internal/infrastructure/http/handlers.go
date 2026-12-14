package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"mnglib/activity/internal/app"
	"mnglib/activity/internal/domain"
)

type Handler struct {
	repo app.Repo
	now  func() time.Time
}

func NewHandler(repo app.Repo, now func() time.Time) *Handler {
	return &Handler{repo: repo, now: now}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeErrorLog(w, status, message, nil)
}

func writeErrorLog(w http.ResponseWriter, status int, message string, err error) {
	if err != nil {
		slog.Error("request failed", "status", status, "error", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": "activity_error", "message": message},
	})
}

type listResponse struct {
	CatalogID int64  `json:"catalogId"`
	Status    string `json:"status"`
}

func (h *Handler) ListAnime(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	entries, err := app.ListAnime(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}

	result := make([]listResponse, 0, len(entries))
	for _, e := range entries {
		result = append(result, listResponse{CatalogID: e.CatalogID, Status: string(e.Status)})
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) ListManga(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	entries, err := app.ListManga(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}

	result := make([]listResponse, 0, len(entries))
	for _, e := range entries {
		result = append(result, listResponse{CatalogID: e.CatalogID, Status: string(e.Status)})
	}
	writeJSON(w, http.StatusOK, result)
}

type upsertListRequest struct {
	CatalogID int64  `json:"catalogId"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
}

func (h *Handler) UpsertList(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())

	var req upsertListRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
		req.CatalogID <= 0 || req.Kind == "" || req.Status == "" {
		writeError(w, http.StatusUnprocessableEntity, "catalogId, kind and status are required")
		return
	}

	if err := app.UpsertListStatus(r.Context(), h.repo, userID, req.CatalogID, req.Kind, domain.ListStatus(req.Status)); err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type upsertProgressRequest struct {
	CatalogID int64  `json:"catalogId"`
	Episode   string `json:"episode"`
	Progress  int    `json:"progress"`
	Provider  string `json:"provider"`
}

func (h *Handler) UpsertProgress(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())

	var req upsertProgressRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CatalogID <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "catalogId is required")
		return
	}

	err := app.UpsertProgress(r.Context(), h.repo, userID, domain.Progress{
		CatalogID: req.CatalogID,
		Episode:   req.Episode,
		Progress:  req.Progress,
		Provider:  req.Provider,
	}, h.now)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RecentActivity(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	items, err := app.RecentActivity(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) WatchHistory(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	items, err := app.WatchHistory(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) ContinueWatching(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	items, err := app.ContinueWatching(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	stats, err := app.ProfileStats(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *Handler) GenreAffinities(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	affinities, err := app.GenreAffinities(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, affinities)
}

func (h *Handler) Achievements(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())
	achievements, err := app.Achievements(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, achievements)
}

func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFrom(r.Context())

	if r.Method == http.MethodPut {
		var s domain.UserSettings
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid body")
			return
		}
		if err := app.UpsertSettings(r.Context(), h.repo, userID, s); err != nil {
			writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	settings, err := app.GetSettings(r.Context(), h.repo, userID)
	if err != nil {
		writeErrorLog(w, http.StatusInternalServerError, "internal error", err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}
