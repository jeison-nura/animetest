package main

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mnglib/content/internal/app"
)

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func zipOf(t *testing.T, names []string, content func(name string) []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chapter.cbz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write(content(name))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// Each page is as wide as its number, so the order can be read back.
func TestPagesComeOutInReadingOrder(t *testing.T) {
	widths := map[string]int{"c1/page10.png": 10, "c1/page2.png": 2, "c1/page1.png": 1, "__MACOSX/c1/page1.png": 99, "c1/.hidden": 99}
	names := []string{"c1/page10.png", "__MACOSX/c1/page1.png", "c1/page2.png", "c1/.hidden", "c1/page1.png"}
	archive := zipOf(t, names, func(name string) []byte { return pngOf(t, widths[name], 4) })

	pages, err := extractPages(archive, t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	got := []int{}
	for _, page := range pages {
		file, err := os.Open(page)
		if err != nil {
			t.Fatal(err)
		}
		config, _, err := image.DecodeConfig(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, config.Width)
	}
	if !slices.Equal(got, []int{1, 2, 10}) {
		t.Fatalf("widths in order = %v", got)
	}
}

func TestBadArchivesAreRefused(t *testing.T) {
	page := pngOf(t, 4, 4)
	many := make([]string, maxPages+1)
	for i := range many {
		many[i] = "p" + strings.Repeat("x", i) + ".png"
	}
	cases := map[string]struct {
		archive string
		limit   int64
	}{
		"not a zip":         {writeFile(t, []byte("hello")), 1 << 20},
		"not an image":      {zipOf(t, []string{"1.png"}, func(string) []byte { return []byte("<script>") }), 1 << 20},
		"no pages":          {zipOf(t, []string{".DS_Store"}, func(string) []byte { return page }), 1 << 20},
		"too many pages":    {zipOf(t, many, func(string) []byte { return page }), 1 << 30},
		"expands too large": {zipOf(t, []string{"1.png", "2.png"}, func(string) []byte { return page }), int64(len(page))},
		"huge dimensions":   {zipOf(t, []string{"1.png"}, func(string) []byte { return pngOf(t, 20000, 3000) }), 1 << 30},
	}
	for name, tc := range cases {
		if _, err := extractPages(tc.archive, t.TempDir(), tc.limit); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func writeFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.zip")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type uploadRecorder struct {
	app.ObjectStore
	keys []string
}

func (u *uploadRecorder) Upload(_ context.Context, key, path string) error {
	u.keys = append(u.keys, key)
	_, err := os.Stat(path)
	return err
}

func TestChapterPagesBecomeWebP(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	archive := zipOf(t, []string{"1.png", "2.png"}, func(name string) []byte {
		if name == "1.png" {
			return pngOf(t, 400, 600)
		}
		return pngOf(t, 3200, 4800) // wider than we serve
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	storage := &uploadRecorder{}
	runner := &transcodeRunner{
		logger: logger, ffmpegBin: ffmpeg, storage: storage, maxUploadBytes: 1 << 30,
		service: app.NewService(nil, nil, jobRepoStub{}, nil, nil, nil, app.Config{}, logger),
	}

	pages, err := runner.processChapter(context.Background(), archive, t.TempDir(), TranscodeRequest{JobID: "j", SourceID: 9})
	if err != nil {
		t.Fatal(err)
	}
	want := []app.PageInfo{
		{PageNumber: 1, ImageKey: "media/9/pages/0001.webp", Width: 400, Height: 600},
		{PageNumber: 2, ImageKey: "media/9/pages/0002.webp", Width: 1600, Height: 2400},
	}
	if !slices.Equal(pages, want) {
		t.Fatalf("pages = %+v", pages)
	}
	if !slices.Equal(storage.keys, []string{want[0].ImageKey, want[1].ImageKey}) {
		t.Fatalf("uploaded = %v", storage.keys)
	}
}
