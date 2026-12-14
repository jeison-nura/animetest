package app

import (
	"context"
	"time"

	"io"
	"log/slog"

	"mnglib/content/internal/domain"
)

type mockSourceRepo struct {
	getByIDResult  *domain.Source
	getByIDErr     error
	listResult     []*domain.Source
	listErr        error
	setStatusCalls int
	lastStatus     domain.SourceStatus
	lastInserted   *domain.Source
	reviews        []domain.ReviewStatus
	reviewErr      error
	pages          []PageInfo
	readyCalls     int
}

func (m *mockSourceRepo) ListForReview(context.Context, domain.ReviewStatus, int) ([]ReviewItem, error) {
	return []ReviewItem{}, nil
}
func (m *mockSourceRepo) Review(_ context.Context, _ int64, to domain.ReviewStatus, _, _ string) error {
	if m.reviewErr == nil {
		m.reviews = append(m.reviews, to)
	}
	return m.reviewErr
}

func (m *mockSourceRepo) Insert(ctx context.Context, s *domain.Source) error {
	m.lastInserted = s
	return nil
}
func (m *mockSourceRepo) GetByID(ctx context.Context, id int64) (*domain.Source, error) {
	return m.getByIDResult, m.getByIDErr
}
func (m *mockSourceRepo) ListByEntry(ctx context.Context, id int64, kind domain.SourceKind, num float64) ([]*domain.Source, error) {
	return m.listResult, m.listErr
}
func (m *mockSourceRepo) SetStatus(ctx context.Context, id int64, status domain.SourceStatus) error {
	m.setStatusCalls++
	m.lastStatus = status
	return nil
}
func (m *mockSourceRepo) MarkReady(ctx context.Context, id int64, key string) error {
	m.readyCalls++
	m.setStatusCalls++
	m.lastStatus = domain.StatusReady
	return nil
}
func (m *mockSourceRepo) ListReadyPages(ctx context.Context, id int64) ([]PageInfo, error) {
	return m.pages, nil
}
func (m *mockSourceRepo) InsertPages(ctx context.Context, id int64, pages []PageInfo) error {
	m.pages = pages
	return nil
}

type mockProviderRepo struct {
	getBySlugResult *domain.Provider
	getBySlugErr    error
}

func (m *mockProviderRepo) GetBySlug(ctx context.Context, slug string) (*domain.Provider, error) {
	return m.getBySlugResult, m.getBySlugErr
}
func (m *mockProviderRepo) Create(ctx context.Context, p *domain.Provider) error { return nil }

type mockJobRepo struct {
	getResult     *domain.UploadJob
	getErr        error
	insertCalls   int
	setStateCalls int
	queuedCalls   int
}

func (m *mockJobRepo) QueueTranscode(context.Context, string, string) error {
	m.queuedCalls++
	return nil
}

func (m *mockJobRepo) Insert(ctx context.Context, job *domain.UploadJob) error {
	m.insertCalls++
	return nil
}
func (m *mockJobRepo) GetByID(ctx context.Context, id string) (*domain.UploadJob, error) {
	return m.getResult, m.getErr
}
func (m *mockJobRepo) SetState(ctx context.Context, id, state string, progress int, errMsg string) error {
	m.setStateCalls++
	return nil
}

type mockStorage struct {
	presignGetURL   string
	presignGetErr   error
	presignGetCalls int
	presignPutCalls int
	downloadErr     error
	uploadErr       error
	size            int64
	sizeErr         error
	deleted         []string
	objects         map[string][]byte
}

func (m *mockStorage) Read(_ context.Context, key string, _ int64) ([]byte, error) {
	content, ok := m.objects[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return content, nil
}

func (m *mockStorage) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	m.presignGetCalls++
	if m.presignGetURL == "" && m.presignGetErr == nil {
		return "https://media.test/" + key + "?signed", nil
	}
	return m.presignGetURL, m.presignGetErr
}
func (m *mockStorage) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	m.presignPutCalls++
	return "https://example.com/put", nil
}
func (m *mockStorage) Download(context.Context, string, string, int64) error { return m.downloadErr }
func (m *mockStorage) Upload(ctx context.Context, key, src string) error     { return nil }

func (m *mockStorage) Size(context.Context, string) (int64, error) { return m.size, m.sizeErr }
func (m *mockStorage) Delete(_ context.Context, key string) error {
	m.deleted = append(m.deleted, key)
	return nil
}

type mockRoleAuthorizer struct {
	allowed bool
	err     error
}

func (m *mockRoleAuthorizer) HasRole(context.Context, string, Role) (bool, error) {
	return m.allowed, m.err
}

func newTestService(sources SourceRepo, providers ProviderRepo, jobs JobRepo, storage ObjectStore) *Service {
	return NewService(sources, providers, jobs, storage, &mockRoleAuthorizer{allowed: true}, Config{
		MediaBucket:    "test-bucket",
		PresignTTL:     time.Hour,
		MaxUploadBytes: 1024,
	}, newTestLogger())
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func sources() SourceRepo {
	return &mockSourceRepo{}
}
