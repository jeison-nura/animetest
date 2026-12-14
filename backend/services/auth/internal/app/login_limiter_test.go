package app

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"mnglib/auth/internal/domain"
)

func TestLoginBlocksAnEmailAfterTooManyFailures(t *testing.T) {
	hasher := &mockHasher{verify: false}
	svc := newTestService(&mockUserRepo{getByEmailResult: readyUser("u")}, &mockRefreshRepo{}, hasher, &mockIssuer{})
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }

	for i := 0; i < maxLoginFailures; i++ {
		if _, err := svc.Login(t.Context(), "a@b.io", "wrong"); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	// Even the right password is refused, whatever the spelling of the email.
	hasher.verify = true
	if _, err := svc.Login(t.Context(), " A@B.io ", "right"); !errors.Is(err, domain.ErrTooManyAttempts) {
		t.Fatalf("blocked attempt: %v", err)
	}
	if _, err := svc.Login(t.Context(), "other@b.io", "right"); err != nil {
		t.Fatalf("another account must not be blocked: %v", err)
	}

	now = now.Add(loginWindow + time.Second)
	if _, err := svc.Login(t.Context(), "a@b.io", "right"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestLoginSuccessClearsTheFailures(t *testing.T) {
	hasher := &mockHasher{}
	svc := newTestService(&mockUserRepo{getByEmailResult: readyUser("u")}, &mockRefreshRepo{}, hasher, &mockIssuer{})

	for round := 0; round < 3; round++ {
		hasher.verify = false
		for i := 0; i < maxLoginFailures-1; i++ {
			svc.Login(t.Context(), "a@b.io", "wrong")
		}
		hasher.verify = true
		if _, err := svc.Login(t.Context(), "a@b.io", "right"); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
}

func TestLoginLimiterForgetsExpiredEmails(t *testing.T) {
	limiter := newLoginLimiter()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < sweepAbove+1; i++ {
		limiter.reserve(fmt.Sprintf("%d@b.io", i), start)
	}
	limiter.reserve("late@b.io", start.Add(loginWindow+time.Second))

	if len(limiter.attempts) != 1 {
		t.Fatalf("kept %d emails", len(limiter.attempts))
	}
}
