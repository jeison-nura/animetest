package http

import (
	"net/http"
	"strconv"
	"unicode/utf8"

	"mnglib/content/internal/domain"
)

const maxReasonLength = 500

// GET /admin/sources?review=pending_review
func (h *Handler) ListForReview(w http.ResponseWriter, r *http.Request) {
	status := domain.ReviewStatus(r.URL.Query().Get("review"))
	if status == "" {
		status = domain.ReviewPending
	}
	if !status.Valid() {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("validation_failed", "unknown review status"))
		return
	}
	items, err := h.service.ListForReview(r.Context(), userIDFromRequest(r), status)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// POST /admin/sources/{id}/approve
func (h *Handler) Approve(w http.ResponseWriter, r *http.Request) {
	h.moderate(w, r, domain.ReviewApproved, "")
}

// POST /admin/sources/{id}/reject {"reason": "..."}
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	h.moderateWithReason(w, r, domain.ReviewRejected)
}

// POST /admin/sources/{id}/takedown {"reason": "..."}
func (h *Handler) Takedown(w http.ResponseWriter, r *http.Request) {
	h.moderateWithReason(w, r, domain.ReviewTakenDown)
}

func (h *Handler) moderateWithReason(w http.ResponseWriter, r *http.Request, to domain.ReviewStatus) {
	var req struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) || utf8.RuneCountInString(req.Reason) > maxReasonLength {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody("validation_failed", "a reason of at most 500 characters is required"))
		return
	}
	h.moderate(w, r, to, req.Reason)
}

func (h *Handler) moderate(w http.ResponseWriter, r *http.Request, to domain.ReviewStatus, reason string) {
	sourceID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || sourceID <= 0 {
		writeDomainError(w, domain.ErrNotFound)
		return
	}
	if err := h.service.Moderate(r.Context(), userIDFromRequest(r), sourceID, to, reason); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
