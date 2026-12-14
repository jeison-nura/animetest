package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

type deliveryStub struct {
	mu    sync.Mutex
	calls []string
}

func (d *deliveryStub) record(call string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, call)
	return nil
}
func (d *deliveryStub) Ack(...nats.AckOpt) error        { return d.record("ack") }
func (d *deliveryStub) Nak(...nats.AckOpt) error        { return d.record("nak") }
func (d *deliveryStub) Term(...nats.AckOpt) error       { return d.record("term") }
func (d *deliveryStub) InProgress(...nats.AckOpt) error { return d.record("progress") }

// slowStorage keeps a job busy for a while, or until the worker is stopped.
type slowStorage struct {
	app.ObjectStore
	busy time.Duration
}

func (s slowStorage) Size(ctx context.Context, _ string) (int64, error) {
	select {
	case <-time.After(s.busy):
		return 0, errors.New("broken input")
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

type failedSources struct {
	app.SourceRepo
	statuses []domain.SourceStatus
}

func (f *failedSources) SetStatus(_ context.Context, _ int64, status domain.SourceStatus) error {
	f.statuses = append(f.statuses, status)
	return nil
}

func processOneJob(t *testing.T, ctx context.Context, busy time.Duration) (*deliveryStub, *failedSources) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sources := &failedSources{}
	runner := &transcodeRunner{
		logger:    logger,
		service:   app.NewService(sources, nil, jobRepoStub{}, nil, nil, nil, app.Config{}, logger),
		storage:   slowStorage{busy: busy},
		workDir:   t.TempDir(),
		heartbeat: 10 * time.Millisecond,
	}
	message := &deliveryStub{}
	runner.process(ctx, message, []byte(`{"jobId":"j","sourceId":1,"bucket":"media","key":"k"}`))
	return message, sources
}

func TestLongJobsKeepTheirMessageAlive(t *testing.T) {
	message, _ := processOneJob(t, context.Background(), 200*time.Millisecond)

	beats := len(message.calls) - 1
	if beats < 3 || message.calls[len(message.calls)-1] != "term" {
		t.Fatalf("calls = %v, want heartbeats and then one term", message.calls)
	}
}

func TestStoppingTheWorkerReturnsTheJobToTheQueue(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, stop)

	message, sources := processOneJob(t, ctx, time.Minute)

	if !slices.Contains(message.calls, "nak") || slices.Contains(message.calls, "term") {
		t.Errorf("calls = %v, want nak and no term", message.calls)
	}
	if len(sources.statuses) != 0 {
		t.Errorf("source was marked %v by a shutdown", sources.statuses)
	}
}
