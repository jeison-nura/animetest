package http

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

const maxBodyBytes = 16 << 10

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

// decodeJSON accepts exactly one small JSON object with known fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

// Publishers cannot create "internal" providers: that kind is the platform itself.
func validProvider(slug, name string, kind domain.ProviderKind) bool {
	switch kind {
	case "", domain.ProviderScan, domain.ProviderExternal:
	default:
		return false
	}
	return len(slug) >= 3 && len(slug) <= 50 && slugPattern.MatchString(slug) &&
		name != "" && utf8.RuneCountInString(name) <= 100
}

func validSource(req app.RegisterSourceRequest) bool {
	switch req.Kind {
	case domain.KindEpisode, domain.KindChapter:
	default:
		return false
	}
	switch req.Format {
	case domain.FormatHLS, domain.FormatMP4, domain.FormatImages:
		if req.ExternalURL == "" {
			break
		}
		fallthrough
	case domain.FormatLink:
		// Only https: the URL will be rendered as a link.
		parsed, err := url.Parse(req.ExternalURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || len(req.ExternalURL) > 2048 {
			return false
		}
	default:
		return false
	}
	return req.ProviderSlug != "" && req.EntryID > 0 && req.Number > 0 &&
		req.Language != "" && len(req.Language) <= 35 &&
		len(req.Title) <= 200 && len(req.Quality) <= 20
}

func validFilename(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 &&
		!strings.ContainsAny(name, `/\`)
}
