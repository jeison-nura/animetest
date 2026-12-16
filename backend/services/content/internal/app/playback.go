package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"mnglib/content/internal/domain"
)

const (
	masterPlaylist  = "master.m3u8"
	maxPlaylistSize = 1 << 20
)

// Only the names the transcode worker writes are ever read or signed.
var (
	variantName = regexp.MustCompile(`^stream_\d+\.m3u8$`)
	segmentName = regexp.MustCompile(`^seg_\d+_\d+\.ts$`)
)

// GetStreamHandle says where to play a source from.
func (s *Service) GetStreamHandle(ctx context.Context, userID string, sourceID int64) (*StreamHandle, error) {
	source, err := s.playable(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	handle := &StreamHandle{SourceID: source.ID, ExpiresAt: s.now().Add(s.cfg.PresignTTL)}
	switch source.Format {
	case domain.FormatHLS, domain.FormatMP4: // uploads of both become HLS
		handle.Format = string(domain.FormatHLS)
		handle.URL = fmt.Sprintf("/sources/media/%d/hls/%s", source.ID, masterPlaylist)
	case domain.FormatLink:
		handle.Format = string(domain.FormatLink)
		handle.URL = source.ExternalURL
	default:
		return nil, domain.ErrNotFound
	}
	return handle, nil
}

// GetPlaylist returns one HLS playlist with every segment signed. Signing only
// the master would not give access to the rest.
func (s *Service) GetPlaylist(ctx context.Context, userID string, sourceID int64, name string) ([]byte, error) {
	isMaster := name == masterPlaylist
	if !isMaster && !variantName.MatchString(name) {
		return nil, domain.ErrNotFound
	}
	source, err := s.playable(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("media/%d/hls/", source.ID)
	content, err := s.storage.Read(ctx, prefix+name, maxPlaylistSize)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(content), "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case isMaster && variantName.MatchString(line): // relative: comes back here
		case !isMaster && segmentName.MatchString(line):
			signed, err := s.storage.PresignGet(ctx, prefix+line, s.cfg.PresignTTL)
			if err != nil {
				return nil, fmt.Errorf("sign segment: %w", err)
			}
			lines[i] = signed
		default:
			return nil, fmt.Errorf("unexpected line in %s of source %d", name, source.ID)
		}
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// GetSignedPages returns a chapter's pages in order, each with a short-lived URL.
func (s *Service) GetSignedPages(ctx context.Context, userID string, sourceID int64) ([]SignedPage, error) {
	source, err := s.playable(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	if source.Format != domain.FormatImages {
		return nil, domain.ErrNotFound
	}
	pages, err := s.sources.ListReadyPages(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, domain.ErrNotFound
	}
	signed := make([]SignedPage, 0, len(pages))
	for _, page := range pages {
		url, err := s.storage.PresignGet(ctx, page.ImageKey, s.cfg.PresignTTL)
		if err != nil {
			return nil, fmt.Errorf("sign page %d: %w", page.PageNumber, err)
		}
		signed = append(signed, SignedPage{Number: page.PageNumber, URL: url, Width: page.Width, Height: page.Height})
	}
	return signed, nil
}

// playable returns the source if this user may watch it: anyone when it is
// visible, and admins also while they review it. Checked on every request, so
// a takedown applies to the next playlist.
func (s *Service) playable(ctx context.Context, userID string, sourceID int64) (*domain.Source, error) {
	source, err := s.sources.GetByID(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if source.Visible() {
		provider, err := s.providers.GetBySlug(ctx, source.ProviderID)
		if err != nil {
			return nil, fmt.Errorf("provider of source %d: %w", sourceID, err)
		}
		if provider.Status == "active" {
			return source, nil
		}
	}
	if source.Status != domain.StatusReady {
		return nil, domain.ErrNotFound
	}
	if err := s.requireAdmin(ctx, userID); err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return nil, domain.ErrNotFound // do not reveal that it exists
		}
		return nil, err
	}
	return source, nil
}
