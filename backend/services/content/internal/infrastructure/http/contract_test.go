package http

import (
	"encoding/json"
	"strings"
	"testing"

	"mnglib/content/internal/domain"
)

// A publisher needs the id from POST /provider/sources to start the upload.
func TestSourceJSONIncludesItsID(t *testing.T) {
	body, err := json.Marshal(domain.Source{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"id":7`) {
		t.Fatalf("got %s", body)
	}
}
