package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"mnglib/content/internal/domain"
)

// testdata holds what the transcode worker's ffmpeg command really writes.
func playbackFixture(t *testing.T, review domain.ReviewStatus, isAdmin bool) (*Service, *mockSourceRepo, *mockStorage) {
	t.Helper()
	objects := map[string][]byte{}
	for _, name := range []string{"master.m3u8", "stream_0.m3u8", "stream_1.m3u8"} {
		content, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		objects["media/7/hls/"+name] = content
	}
	sources := &mockSourceRepo{getByIDResult: &domain.Source{
		ID: 7, ProviderID: "scan", Format: domain.FormatHLS, Status: domain.StatusReady, ReviewStatus: review,
	}}
	providers := &mockProviderRepo{getBySlugResult: &domain.Provider{Status: "active", OwnerID: strPtr("owner")}}
	storage := &mockStorage{objects: objects}
	service := newTestService(sources, providers, nil, storage, nil)
	service.roles = &mockRoleAuthorizer{allowed: isAdmin}
	return service, sources, storage
}

func TestPlaybackNeedsAnApprovedSourceOrAnAdmin(t *testing.T) {
	cases := []struct {
		name    string
		review  domain.ReviewStatus
		isAdmin bool
		allowed bool
	}{
		{"viewer, approved", domain.ReviewApproved, false, true},
		{"viewer, pending", domain.ReviewPending, false, false},
		{"viewer, taken down", domain.ReviewTakenDown, false, false},
		{"admin previews pending", domain.ReviewPending, true, true},
	}
	for _, tc := range cases {
		service, _, storage := playbackFixture(t, tc.review, tc.isAdmin)
		_, grantErr := service.GetStreamHandle(t.Context(), "user", 7)
		_, listErr := service.GetPlaylist(t.Context(), "user", 7, "stream_0.m3u8")
		for what, err := range map[string]error{"grant": grantErr, "playlist": listErr} {
			if tc.allowed && err != nil {
				t.Errorf("%s: %s refused: %v", tc.name, what, err)
			}
			if !tc.allowed && !errors.Is(err, domain.ErrNotFound) {
				t.Errorf("%s: %s = %v, want not found", tc.name, what, err)
			}
		}
		if !tc.allowed && storage.presignGetCalls != 0 {
			t.Errorf("%s: media was signed", tc.name)
		}
	}
}

func TestMasterPlaylistKeepsItsRelativeVariants(t *testing.T) {
	service, _, storage := playbackFixture(t, domain.ReviewApproved, false)
	master, err := service.GetPlaylist(t.Context(), "user", 7, "master.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(master), "\nstream_0.m3u8") || !strings.Contains(string(master), "\nstream_1.m3u8") {
		t.Fatalf("variants must resolve against this same endpoint:\n%s", master)
	}
	if storage.presignGetCalls != 0 {
		t.Fatal("the master has no media to sign")
	}
}

func TestEverySegmentOfAVariantIsSigned(t *testing.T) {
	service, _, storage := playbackFixture(t, domain.ReviewApproved, false)
	playlist, err := service.GetPlaylist(t.Context(), "user", 7, "stream_1.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(playlist)), "\n") {
		if !strings.HasPrefix(line, "#") && line != "https://media.test/media/7/hls/seg_1_000.ts?signed" {
			t.Errorf("unsigned line %q", line)
		}
	}
	if storage.presignGetCalls != 1 {
		t.Errorf("signed %d objects", storage.presignGetCalls)
	}
}

// A playlist is data: it must never make us sign something outside its own media.
func TestForeignLinesAndNamesAreRefused(t *testing.T) {
	service, _, storage := playbackFixture(t, domain.ReviewApproved, false)
	storage.objects["media/7/hls/stream_0.m3u8"] = []byte("#EXTM3U\n../../8/hls/seg_0_000.ts\n")
	if _, err := service.GetPlaylist(t.Context(), "user", 7, "stream_0.m3u8"); err == nil {
		t.Error("signed a path outside the source")
	}
	for _, name := range []string{"seg_0_000.ts", "../master.m3u8", "other.m3u8"} {
		if _, err := service.GetPlaylist(t.Context(), "user", 7, name); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if storage.presignGetCalls != 0 {
		t.Errorf("signed %d objects", storage.presignGetCalls)
	}
}

func TestSuspendedProvidersAndUnplayableFormatsGetNoGrant(t *testing.T) {
	service, sources, _ := playbackFixture(t, domain.ReviewApproved, false)
	sources.getByIDResult.Format = domain.FormatImages
	if _, err := service.GetStreamHandle(t.Context(), "user", 7); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("images are not a stream: %v", err)
	}
	sources.getByIDResult.Format = domain.FormatHLS
	service.providers = &mockProviderRepo{getBySlugResult: &domain.Provider{Status: "suspended"}}
	if _, err := service.GetStreamHandle(t.Context(), "user", 7); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("suspended provider: %v", err)
	}
}

func TestGrantPointsAtThePlaylistOrTheExternalLink(t *testing.T) {
	service, sources, _ := playbackFixture(t, domain.ReviewApproved, false)
	handle, err := service.GetStreamHandle(t.Context(), "user", 7)
	if err != nil || handle.URL != "/sources/media/7/hls/master.m3u8" || handle.Format != "hls" {
		t.Fatalf("hls grant = %+v, %v", handle, err)
	}
	sources.getByIDResult.Format = domain.FormatLink
	sources.getByIDResult.ExternalURL = "https://example.com/ep"
	handle, err = service.GetStreamHandle(t.Context(), "user", 7)
	if err != nil || handle.URL != "https://example.com/ep" || handle.Format != "link" {
		t.Fatalf("link grant = %+v, %v", handle, err)
	}
}
