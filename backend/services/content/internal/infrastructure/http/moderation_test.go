package http

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"mnglib/content/internal/app"
	"mnglib/content/internal/domain"
)

type stubModeration struct {
	stubContentService
	err    error
	to     domain.ReviewStatus
	reason string
	admin  string
}

func (s *stubModeration) Moderate(_ context.Context, userID string, _ int64, to domain.ReviewStatus, reason string) error {
	s.admin, s.to, s.reason = userID, to, reason
	return s.err
}

func (s *stubModeration) ListForReview(_ context.Context, _ string, status domain.ReviewStatus) ([]app.ReviewItem, error) {
	s.to = status
	return []app.ReviewItem{}, s.err
}

func TestModerationEndpoints(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		err                      error
		status                   int
		to                       domain.ReviewStatus
	}{
		{"queue defaults to pending", "GET", "/admin/sources", "", nil, 200, domain.ReviewPending},
		{"queue by status", "GET", "/admin/sources?review=approved", "", nil, 200, domain.ReviewApproved},
		{"queue unknown status", "GET", "/admin/sources?review=nope", "", nil, 422, ""},
		{"approve", "POST", "/admin/sources/7/approve", "", nil, 204, domain.ReviewApproved},
		{"reject", "POST", "/admin/sources/7/reject", `{"reason":"blurry"}`, nil, 204, domain.ReviewRejected},
		{"takedown", "POST", "/admin/sources/7/takedown", `{"reason":"rights"}`, nil, 204, domain.ReviewTakenDown},
		{"reject without reason", "POST", "/admin/sources/7/reject", `{}`, domain.ErrReasonRequired, 422, domain.ReviewRejected},
		{"reason too long", "POST", "/admin/sources/7/reject", `{"reason":"` + strings.Repeat("a", 501) + `"}`, nil, 422, ""},
		{"bad id", "POST", "/admin/sources/abc/approve", "", nil, 404, ""},
		{"not admin", "POST", "/admin/sources/7/approve", "", domain.ErrForbidden, 403, domain.ReviewApproved},
		{"unknown source", "POST", "/admin/sources/7/approve", "", domain.ErrNotFound, 404, domain.ReviewApproved},
		{"wrong state", "POST", "/admin/sources/7/approve", "", domain.ErrInvalidTransition, 409, domain.ReviewApproved},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := &stubModeration{err: tc.err}
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("X-User-Id", "admin-1")
			response := httptest.NewRecorder()
			NewRouter(NewHandler(service)).ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if service.to != tc.to {
				t.Errorf("service got %q, want %q", service.to, tc.to)
			}
		})
	}
}
