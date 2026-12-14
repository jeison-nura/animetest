package http

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"unicode/utf8"
)

const maxBodyBytes = 16 << 10

// The web client applies the same rules; this is the check that counts.
var (
	emailPattern    = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{3,24}$`)
)

func validRegistration(email, username, password string) bool {
	length := utf8.RuneCountInString(password)
	return len(email) <= 254 && emailPattern.MatchString(email) &&
		usernamePattern.MatchString(username) && length >= 8 && length <= 128
}

// decodeJSON accepts exactly one small JSON object with known fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}
