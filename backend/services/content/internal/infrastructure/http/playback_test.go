package http

import (
	"context"
	"net/http/httptest"
	"testing"
)

type stubPlayback struct{ stubContentService }

func (stubPlayback) GetPlaylist(_ context.Context, userID string, id int64, name string) ([]byte, error) {
	return []byte("#EXTM3U " + userID + " " + name), nil
}

func TestPlaylistIsServedAsHLSAndNeverCached(t *testing.T) {
	request := httptest.NewRequest("GET", "/sources/media/7/hls/stream_0.m3u8", nil)
	request.Header.Set("X-User-Id", "u1")
	response := httptest.NewRecorder()
	NewRouter(NewHandler(&stubPlayback{})).ServeHTTP(response, request)

	if response.Code != 200 || response.Body.String() != "#EXTM3U u1 stream_0.m3u8" {
		t.Fatalf("%d %q", response.Code, response.Body)
	}
	if got := response.Header().Get("Content-Type"); got != "application/vnd.apple.mpegurl" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}
