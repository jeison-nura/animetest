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
	for i := 0; i < 1000; i++ {
		limiter.reserve(fmt.Sprintf("%d@b.io", i), "", start)
	}
	limiter.reserve("late@b.io", "", start.Add(loginWindow+time.Second))

	if len(limiter.attempts) != 2 { // one per account and one per account+address
		t.Fatalf("kept %d emails", len(limiter.attempts))
	}
}

func TestOneAddressCannotLockTheOwnerOut(t *testing.T) {
	hasher := &mockHasher{}
	svc := newTestService(&mockUserRepo{getByEmailResult: readyUser("u")}, &mockRefreshRepo{}, hasher, &mockIssuer{})
	attacker := WithClientIP(t.Context(), "10.0.0.1")
	for i := 0; i < maxLoginFailures*3; i++ {
		svc.Login(attacker, "a@b.io", "wrong")
	}
	hasher.verify = true

	if _, err := svc.Login(WithClientIP(t.Context(), "10.0.0.2"), "a@b.io", "right"); err != nil {
		t.Fatalf("owner from another address: %v", err)
	}
	if _, err := svc.Login(attacker, "a@b.io", "right"); !errors.Is(err, domain.ErrTooManyAttempts) {
		t.Fatalf("attacker: %v", err)
	}
}

func TestManyAddressesStillHitTheAccountCeiling(t *testing.T) {
	svc := newTestService(&mockUserRepo{getByEmailResult: readyUser("u")}, &mockRefreshRepo{}, &mockHasher{}, &mockIssuer{})
	for i := 0; i < maxAccountFailures; i++ {
		svc.Login(WithClientIP(t.Context(), fmt.Sprint(i)), "a@b.io", "wrong")
	}

	_, err := svc.Login(WithClientIP(t.Context(), "fresh"), "a@b.io", "wrong")
	if !errors.Is(err, domain.ErrTooManyAttempts) {
		t.Fatalf("error = %v", err)
	}
}

// Flooding the table with made-up emails must not reset a blocked account.
func TestFloodingTheLimiterKeepsBlockedCounters(t *testing.T) {
	limiter := newLoginLimiter()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxLoginFailures; i++ {
		limiter.reserve("target@b.io", "ip", now)
	}
	for i := 0; i < 5*maxTrackedKeys; i++ {
		limiter.reserve(fmt.Sprintf("%d@b.io", i), "ip", now)
	}

	if len(limiter.attempts) > maxTrackedKeys {
		t.Fatalf("tracked %d keys", len(limiter.attempts))
	}
	if limiter.reserve("target@b.io", "ip", now) {
		t.Fatal("the flood reset the blocked counter")
	}
}

// An unknown email must cost the same and fail the same way as a real one.
func TestUnknownEmailsAreCheckedLikeRealOnes(t *testing.T) {
	users := &mockUserRepo{getByEmailErr: domain.ErrInvalidCredentials}
	svc := newTestService(users, &mockRefreshRepo{}, &mockHasher{err: domain.ErrBusy}, &mockIssuer{})

	if _, err := svc.Login(t.Context(), "nobody@b.io", "secret123"); !errors.Is(err, domain.ErrBusy) {
		t.Fatalf("error = %v, want the same busy error a real account gets", err)
	}
}
