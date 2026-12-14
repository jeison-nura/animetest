package app

import (
	"context"
	"fmt"
	"time"

	"mnglib/content/internal/domain"
)

// ObjectStorage is the exported name retained for the composition root.
type ObjectStorage = ObjectStore

type Config struct {
	MediaBucket    string
	PresignTTL     time.Duration
	MaxUploadBytes int64
	InternalSlug   string
	ExternalDomain string
}

type StreamHandle struct {
	SourceID  int64     `json:"sourceId"`
	Format    string    `json:"format"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type SignedPage struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type RegisterSourceRequest struct {
	ProviderSlug string              `json:"providerSlug"`
	EntryID      int64               `json:"entryId"`
	Kind         domain.SourceKind   `json:"kind"`
	Number       float64             `json:"number"`
	Title        string              `json:"title"`
	Language     string              `json:"language"`
	Quality      string              `json:"quality"`
	Format       domain.SourceFormat `json:"format"`
	ExternalURL  string              `json:"externalUrl,omitempty"`
}

type StartUploadRequest struct {
	SourceID int64  `json:"sourceId"`
	Filename string `json:"filename"`
}

type UploadHandle struct {
	JobID     string    `json:"jobId"`
	SourceID  int64     `json:"sourceId"`
	UploadURL string    `json:"uploadUrl"`
	Key       string    `json:"-"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func uploadKeyFor(sourceID int64, filename string) string {
	return fmt.Sprintf("uploads/%d/%s", sourceID, filename)
}

func playlistKeyFor(sourceID int64, format domain.SourceFormat) string {
	if format == domain.FormatMP4 {
		return fmt.Sprintf("media/%d/master.mp4", sourceID)
	}
	return fmt.Sprintf("media/%d/hls/master.m3u8", sourceID)
}

// EnsureDependencies is retained for existing startup wiring.
func (s *Service) EnsureDependencies(context.Context) error {
	return nil
}
