package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"

	"mnglib/content/internal/app"
)

const (
	maxPages      = 500
	maxPageBytes  = 20 << 20
	maxPagePixels = 40_000_000 // decoding costs memory per pixel, not per byte
	// Served pages are at most this wide; long strips keep their height.
	pageFilter = "scale=w='min(1600,iw)':h='min(16000,ih)':force_original_aspect_ratio=decrease"
)

// processChapter turns an uploaded archive into numbered WebP pages in storage.
func (r *transcodeRunner) processChapter(ctx context.Context, archive, workDir string, req TranscodeRequest) ([]app.PageInfo, error) {
	originals, err := extractPages(archive, workDir, r.maxUploadBytes)
	if err != nil {
		return nil, err
	}
	pages := make([]app.PageInfo, 0, len(originals))
	for i, original := range originals {
		number := i + 1
		name := fmt.Sprintf("%04d.webp", number)
		converted := filepath.Join(workDir, name)
		// Re-encoding also drops metadata and anything hidden in the file.
		output, err := exec.CommandContext(ctx, r.ffmpegBin, "-v", "error", "-y", "-i", original,
			"-frames:v", "1", "-vf", pageFilter, "-c:v", "libwebp", "-quality", "85", "-map_metadata", "-1", converted).CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("convert page %d: %w: %s", number, err, strings.TrimSpace(string(output)))
		}
		config, err := imageConfig(converted)
		if err != nil {
			return nil, fmt.Errorf("read converted page %d: %w", number, err)
		}
		key := fmt.Sprintf("media/%d/pages/%s", req.SourceID, name)
		if err := r.storage.Upload(ctx, key, converted); err != nil {
			return nil, fmt.Errorf("upload page %d: %w", number, err)
		}
		pages = append(pages, app.PageInfo{PageNumber: number, ImageKey: key, Width: config.Width, Height: config.Height})
		if err := r.service.HandleTranscodeProgress(context.WithoutCancel(ctx), req.JobID, req.SourceID, number*100/len(originals)); err != nil {
			r.logger.Warn("progress update failed", "jobId", req.JobID, "page", number, "error", err)
		}
	}
	return pages, nil
}

// extractPages writes the archive's images to dir in reading order. Entry names
// only decide that order: files are renamed, so no path escapes dir.
func extractPages(archive, dir string, maxTotal int64) ([]string, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return nil, fmt.Errorf("open chapter archive: %w", err)
	}
	defer reader.Close()

	var entries []*zip.File
	for _, entry := range reader.File {
		hidden := strings.HasPrefix(path.Base(entry.Name), ".") || strings.Contains(entry.Name, "__MACOSX/")
		if !hidden && !entry.FileInfo().IsDir() {
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 || len(entries) > maxPages {
		return nil, fmt.Errorf("a chapter needs between 1 and %d pages, got %d", maxPages, len(entries))
	}
	slices.SortFunc(entries, func(a, b *zip.File) int { return naturalCompare(a.Name, b.Name) })

	var total int64
	pages := make([]string, 0, len(entries))
	for i, entry := range entries {
		target := filepath.Join(dir, fmt.Sprintf("original_%04d", i+1))
		written, err := extractEntry(entry, target, min(maxPageBytes, maxTotal-total))
		if err != nil {
			return nil, fmt.Errorf("page %q: %w", entry.Name, err)
		}
		total += written
		config, err := imageConfig(target)
		if err != nil {
			return nil, fmt.Errorf("page %q is not a JPEG, PNG or WebP image: %w", entry.Name, err)
		}
		if int64(config.Width)*int64(config.Height) > maxPagePixels {
			return nil, fmt.Errorf("page %q is too large: %dx%d", entry.Name, config.Width, config.Height)
		}
		pages = append(pages, target)
	}
	return pages, nil
}

// extractEntry copies at most limit bytes, whatever size the archive claims.
func extractEntry(entry *zip.File, target string, limit int64) (int64, error) {
	source, err := entry.Open()
	if err != nil {
		return 0, err
	}
	defer source.Close()
	file, err := os.Create(target)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	written, err := io.Copy(file, io.LimitReader(source, limit+1))
	if err == nil && written > limit {
		err = errors.New("the chapter expands beyond the size limit")
	}
	return written, err
}

func imageConfig(file string) (image.Config, error) {
	handle, err := os.Open(file)
	if err != nil {
		return image.Config{}, err
	}
	defer handle.Close()
	config, _, err := image.DecodeConfig(handle)
	return config, err
}

// naturalCompare orders "page2" before "page10".
func naturalCompare(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		numberA, restA := leadingNumber(a)
		numberB, restB := leadingNumber(b)
		if restA != a && restB != b {
			if numberA != numberB {
				return numberA - numberB
			}
			a, b = restA, restB
			continue
		}
		if a[0] != b[0] {
			return int(a[0]) - int(b[0])
		}
		a, b = a[1:], b[1:]
	}
	return len(a) - len(b)
}

func leadingNumber(s string) (int, string) {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	number, _ := strconv.Atoi(s[:end])
	return number, s[end:]
}
