package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"

	"mnglib/content/internal/app"
	contentnats "mnglib/content/internal/infrastructure/nats"
	"mnglib/content/internal/infrastructure/postgres"
	"mnglib/content/internal/infrastructure/storage"
)

// ackWait is how long NATS waits before handing a silent job to someone else.
const ackWait = 5 * time.Minute

// delivery is the part of a NATS message the runner needs.
type delivery interface {
	Ack(...nats.AckOpt) error
	Nak(...nats.AckOpt) error
	Term(...nats.AckOpt) error
	InProgress(...nats.AckOpt) error
}

type TranscodeRequest struct {
	JobID    string `json:"jobId"`
	SourceID int64  `json:"sourceId"`
	Bucket   string `json:"bucket"`
	Key      string `json:"key"`
}

type workerConfig struct {
	natsURL     string
	databaseURL string
	workDir     string
	ffmpegBin   string
	maxUploadMB int64
}

func loadConfig() workerConfig {
	return workerConfig{
		natsURL:     envOr("NATS_URL", "nats://localhost:4222"),
		databaseURL: os.Getenv("DATABASE_URL"),
		workDir:     envOr("WORK_DIR", "/tmp/transcode"),
		ffmpegBin:   envOr("FFMPEG_BIN", "ffmpeg"),
		maxUploadMB: envInt("MAX_UPLOAD_MB", 1024),
	}
}

func envInt(key string, fallback int64) int64 {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := loadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for _, key := range []string{"DATABASE_URL", "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY"} {
		if os.Getenv(key) == "" {
			logger.Error("missing required setting", "name", key)
			os.Exit(1)
		}
	}

	if err := os.MkdirAll(cfg.workDir, 0o755); err != nil {
		logger.Error("work dir setup failed", "error", err)
		os.Exit(1)
	}

	db, sqlDB, err := postgres.Open(ctx, cfg.databaseURL)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	conn, err := nats.Connect(cfg.natsURL,
		nats.Name("mnglib-transcode-worker"),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		logger.Error("nats connection failed", "error", err)
		os.Exit(1)
	}
	defer conn.Drain()
	defer conn.Flush() // runs first: a last Nak must leave before the process exits

	js, err := conn.JetStream()
	if err != nil {
		logger.Error("jetstream setup failed", "error", err)
		os.Exit(1)
	}
	if err := contentnats.EnsureStream(js); err != nil {
		logger.Error("jetstream stream setup failed", "error", err)
		os.Exit(1)
	}

	consumerConfig := &nats.ConsumerConfig{
		Durable:       "transcode-worker",
		FilterSubject: "transcode.requested",
		AckPolicy:     nats.AckExplicitPolicy,
		AckWait:       ackWait,
		MaxDeliver:    3,
	}

	if _, err = js.AddConsumer("MNGLIB", consumerConfig); err != nil && !errors.Is(err, nats.ErrConsumerNameAlreadyInUse) {
		logger.Error("consumer setup failed", "error", err)
		os.Exit(1)
	}

	sub, err := js.PullSubscribe(
		"transcode.requested",
		"transcode-worker",
		nats.BindStream("MNGLIB"),
	)
	if err != nil {
		logger.Error("subscribe failed", "error", err)
		os.Exit(1)
	}
	logger.Info("worker listening", "subject", "transcode.requested")

	objectStore, err := storage.NewObjectStore(ctx, storage.StorageConfig{
		Provider:     envOr("STORAGE_PROVIDER", "s3"),
		Endpoint:     envOr("STORAGE_ENDPOINT", "http://localhost:9000"),
		Region:       envOr("STORAGE_REGION", "us-east-1"),
		AccessKey:    os.Getenv("STORAGE_ACCESS_KEY"),
		SecretKey:    os.Getenv("STORAGE_SECRET_KEY"),
		UsePathStyle: envOr("STORAGE_PATH_STYLE", "true") == "true",
		Bucket:       envOr("MEDIA_BUCKET", "media"),
	})
	if err != nil {
		logger.Error("storage setup failed", "error", err)
		os.Exit(1)
	}

	events := contentnats.NewPublisher(js)
	service := app.NewService(
		postgres.NewSourceRepo(db),
		nil,
		postgres.NewJobRepo(db),
		nil,
		events,
		nil, // the worker handles internal events; it cannot perform publisher writes
		app.Config{},
		logger,
	)

	runner := &transcodeRunner{
		logger:         logger,
		service:        service,
		storage:        objectStore,
		workDir:        cfg.workDir,
		ffmpegBin:      cfg.ffmpegBin,
		maxUploadBytes: cfg.maxUploadMB * 1024 * 1024,
		heartbeat:      ackWait / 5,
	}

	for {
		select {
		case <-ctx.Done():
			logger.Info("worker stopped")
			return
		default:
		}

		// The context lets a shutdown interrupt an idle wait.
		fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		msgs, err := sub.Fetch(1, nats.Context(fetchCtx))
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				continue
			}
			if errors.Is(err, nats.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			logger.Error("fetch failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}

		for _, msg := range msgs {
			runner.process(ctx, msg, msg.Data)
		}
	}
}

type transcodeRunner struct {
	logger         *slog.Logger
	service        *app.Service
	storage        app.ObjectStore
	workDir        string
	ffmpegBin      string
	maxUploadBytes int64
	heartbeat      time.Duration
}

// keepAlive tells NATS the job is still running until the returned stop is called.
func (r *transcodeRunner) keepAlive(msg delivery) (stop func()) {
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(r.heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := msg.InProgress(); err != nil {
					r.logger.Warn("message heartbeat failed", "error", err)
				}
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
	}
}

func (r *transcodeRunner) process(ctx context.Context, msg delivery, data []byte) {
	var req TranscodeRequest
	if err := unmarshalMessage(data, &req); err != nil || req.JobID == "" || req.SourceID <= 0 || req.Bucket == "" || req.Key == "" {
		r.logger.Error("invalid transcode message", "error", err)
		if err := msg.Term(); err != nil {
			r.logger.Error("message term failed", "error", err)
		}
		return
	}

	r.logger.Info("transcode job received", "jobId", req.JobID, "sourceId", req.SourceID)
	stopHeartbeat := r.keepAlive(msg)
	pages, err := r.run(ctx, req)
	stopHeartbeat()
	if err != nil {
		// A shutdown is not the file's fault: give the job back to the queue.
		if ctx.Err() != nil {
			r.logger.Info("transcode interrupted", "jobId", req.JobID)
			if nakErr := msg.Nak(); nakErr != nil {
				r.logger.Error("message nak failed", "error", nakErr)
			}
			return
		}
		publishErr := r.service.HandleTranscodeFailed(context.WithoutCancel(ctx), req.JobID, req.SourceID, err.Error())
		if publishErr != nil {
			r.logger.Error("failed event handling failed", "jobId", req.JobID, "error", publishErr)
		}
		r.logger.Error("transcode failed", "jobId", req.JobID, "sourceId", req.SourceID, "error", err)
		if termErr := msg.Term(); termErr != nil {
			r.logger.Error("message term failed", "error", termErr)
		}
		return
	}

	complete := r.service.HandleTranscodeCompleted
	if pages != nil {
		complete = func(ctx context.Context, jobID string, sourceID int64) error {
			return r.service.HandleChapterProcessed(ctx, jobID, sourceID, pages)
		}
	}
	if err := complete(context.WithoutCancel(ctx), req.JobID, req.SourceID); err != nil {
		r.logger.Error("transcode completion failed", "jobId", req.JobID, "error", err)
		if nakErr := msg.Nak(); nakErr != nil {
			r.logger.Error("message nak failed", "error", nakErr)
		}
		return
	}

	if err := msg.Ack(); err != nil {
		r.logger.Error("message ack failed", "jobId", req.JobID, "error", err)
	}
}

// run processes one upload; chapters return their pages, videos return none.
func (r *transcodeRunner) run(ctx context.Context, req TranscodeRequest) ([]app.PageInfo, error) {
	localInput := filepath.Join(r.workDir, fmt.Sprintf("job-%s-input.mp4", req.JobID))
	outputDir := filepath.Join(r.workDir, fmt.Sprintf("job-%s-out", req.JobID))

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(outputDir)
	defer os.Remove(localInput)

	// Check before downloading so a large object never reaches the disk.
	size, err := r.storage.Size(ctx, req.Key)
	if err != nil {
		return nil, fmt.Errorf("stat input: %w", err)
	}
	if size > r.maxUploadBytes {
		return nil, fmt.Errorf("file size %d exceeds maximum upload size %d bytes", size, r.maxUploadBytes)
	}

	if err := r.download(ctx, req.Key, localInput); err != nil {
		return nil, fmt.Errorf("download input: %w", err)
	}

	// The API only lets chapter sources upload archives.
	if app.IsChapterArchive(req.Key) {
		return r.processChapter(ctx, localInput, outputDir, req)
	}
	if err := r.transcode(ctx, localInput, outputDir, req); err != nil {
		return nil, err
	}
	if err := r.upload(ctx, req.SourceID, outputDir); err != nil {
		return nil, fmt.Errorf("upload hls: %w", err)
	}
	return nil, nil
}

func (r *transcodeRunner) download(ctx context.Context, key, destination string) error {
	return r.storage.Download(ctx, key, destination, r.maxUploadBytes)
}

func (r *transcodeRunner) transcode(ctx context.Context, input, outputDir string, req TranscodeRequest) error {
	// Exits non-zero when the input has no audio stream.
	hasAudio := exec.CommandContext(ctx, r.ffmpegBin, "-v", "error", "-i", input,
		"-map", "0:a:0", "-frames:a", "1", "-f", "null", "-").Run() == nil

	// -2 keeps the source aspect ratio with an even width, as x264 requires.
	args := []string{
		"-i", input,
		"-filter_complex", "[0:v]split=2[v1][v2];[v1]scale=w=-2:h=1080[v1out];[v2]scale=w=-2:h=720[v2out]",
		"-map", "[v1out]", "-c:v:0", "libx264", "-b:v:0", "5000k",
		"-map", "[v2out]", "-c:v:1", "libx264", "-b:v:1", "2800k",
	}
	variants := "v:0 v:1"
	if hasAudio {
		args = append(args, "-map", "a:0", "-map", "a:0", "-c:a", "aac", "-b:a", "128k", "-ac", "2")
		variants = "v:0,a:0 v:1,a:1"
	}
	command := exec.CommandContext(ctx, r.ffmpegBin, append(args,
		"-f", "hls",
		"-hls_time", "4",
		"-hls_playlist_type", "vod",
		"-hls_segment_type", "mpegts",
		"-hls_segment_filename", filepath.Join(outputDir, "seg_%v_%03d.ts"),
		"-master_pl_name", "master.m3u8",
		"-var_stream_map", variants,
		"-progress", "pipe:1",
		"-nostats",
		filepath.Join(outputDir, "stream_%v.m3u8"),
	)...)

	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}

	progressDone := make(chan error, 1)
	go func() {
		progressDone <- readProgress(stdout, func(pct int) {
			if err := r.service.HandleTranscodeProgress(context.WithoutCancel(ctx), req.JobID, req.SourceID, pct); err != nil {
				r.logger.Warn("progress update failed", "jobId", req.JobID, "pct", pct, "error", err)
			}
		})
	}()

	errLines := make(chan string, 1)
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		readLastError(stderr, errLines)
	}()

	// Wait closes the pipes, so both readers must finish first.
	progressErr := <-progressDone
	<-stderrDone
	waitErr := command.Wait()
	if waitErr != nil {
		select {
		case line := <-errLines:
			return fmt.Errorf("ffmpeg: %w: %s", waitErr, line)
		default:
			return fmt.Errorf("ffmpeg: %w", waitErr)
		}
	}
	if progressErr != nil {
		return fmt.Errorf("read ffmpeg progress: %w", progressErr)
	}

	if err := r.service.HandleTranscodeProgress(context.WithoutCancel(ctx), req.JobID, req.SourceID, 100); err != nil {
		return err
	}
	return nil
}

func readProgress(reader io.Reader, callback func(int)) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		if key == "progress" && value == "end" {
			callback(100)
		}
	}
	return scanner.Err()
}

func readLastError(reader io.Reader, lines chan<- string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	last := ""
	for scanner.Scan() {
		last = scanner.Text()
	}
	if last != "" {
		lines <- last
	}
}

func (r *transcodeRunner) upload(ctx context.Context, sourceID int64, dir string) error {
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}

		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		key := fmt.Sprintf("media/%d/hls/%s", sourceID, relative)
		return r.storage.Upload(ctx, key, path)
	})
}

func unmarshalMessage(data []byte, target any) error {
	if !strings.Contains(string(data), "{") {
		return errors.New("invalid json")
	}
	return json.Unmarshal(data, target)
}
