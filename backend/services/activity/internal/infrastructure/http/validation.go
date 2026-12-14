package http

import (
	"encoding/json"
	"io"
	"net/http"

	"mnglib/activity/internal/domain"
)

const (
	maxBodyBytes = 16 << 10
	maxText      = 100
	maxEmail     = 254
)

// decodeJSON accepts exactly one small JSON object with known fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

func validListEntry(req upsertListRequest) bool {
	switch domain.ListStatus(req.Status) {
	case domain.StatusInProgress, domain.StatusCompleted, domain.StatusPlanned, domain.StatusDropped:
	default:
		return false
	}
	return req.CatalogID > 0 && (req.Kind == "anime" || req.Kind == "manga")
}

func validProgress(req upsertProgressRequest) bool {
	return req.CatalogID > 0 && req.Progress >= 0 && req.Progress <= 100 &&
		len(req.Episode) <= maxText && len(req.Provider) <= maxText
}

func validSettings(s domain.UserSettings) bool {
	return len(s.DisplayName) <= maxText && len(s.Email) <= maxEmail &&
		len(s.Language) <= maxText && len(s.Country) <= maxText
}
