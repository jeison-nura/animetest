package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

type jobRepoStub struct{}

func (jobRepoStub) Insert(context.Context, *domain.UploadJob) error { return nil }
func (jobRepoStub) GetByID(_ context.Context, id string) (*domain.UploadJob, error) {
	return &domain.UploadJob{ID: id, SourceID: 1}, nil
}
func (jobRepoStub) SetState(context.Context, string, string, int, string) error { return nil }
func (jobRepoStub) QueueTranscode(context.Context, string, string) error { return nil }

func TestTranscodeProducesBothVariants(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner := &transcodeRunner{
		logger:    logger,
		service:   app.NewService(nil, nil, jobRepoStub{}, nil, nil, app.Config{}, logger),
		ffmpegBin: ffmpeg,
	}

	for name, audio := range map[string]bool{"with audio": true, "without audio": false} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "in.mp4")
			args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=duration=5:size=640x480:rate=24"}
			if audio {
				args = append(args, "-f", "lavfi", "-i", "sine=duration=5", "-shortest")
			}
			if out, err := exec.Command(ffmpeg, append(args, input)...).CombinedOutput(); err != nil {
				t.Fatalf("generate input: %v: %s", err, out)
			}
			output := filepath.Join(dir, "out")
			if err := os.Mkdir(output, 0o755); err != nil {
				t.Fatal(err)
			}

			err := runner.transcode(context.Background(), input, output, TranscodeRequest{JobID: "job", SourceID: 1})
			if err != nil {
				t.Fatalf("transcode: %v", err)
			}

			master, err := os.ReadFile(filepath.Join(output, "master.m3u8"))
			if err != nil {
				t.Fatal(err)
			}
			// 4:3 input must stay 4:3 in both variants.
			for _, want := range []string{"stream_0.m3u8", "stream_1.m3u8", "RESOLUTION=1440x1080", "RESOLUTION=960x720"} {
				if !strings.Contains(string(master), want) {
					t.Errorf("master playlist lacks %q:\n%s", want, master)
				}
			}
			for _, segment := range []string{"seg_0_000.ts", "seg_1_000.ts"} {
				if _, err := os.Stat(filepath.Join(output, segment)); err != nil {
					t.Errorf("missing segment: %v", err)
				}
			}
		})
	}
}

func TestReadLastErrorKeepsTheLastLine(t *testing.T) {
	lines := make(chan string, 1)
	readLastError(strings.NewReader("ffmpeg version 8\nInvalid argument\n"), lines)
	if got := <-lines; got != "Invalid argument" {
		t.Fatalf("got %q", got)
	}
}
