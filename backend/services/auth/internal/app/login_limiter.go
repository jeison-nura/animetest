package app

import (
	"sync"
	"time"
)

const (
	maxLoginFailures = 10
	loginWindow      = 15 * time.Minute
	sweepAbove       = 10_000
)

// loginLimiter bounds password guessing against one account, whatever IP it comes from.
// shortcut: counts live in this process; move them to Postgres when Auth runs more than one instance.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

// reserve counts the attempt before the password is checked, so parallel
// requests cannot slip past the limit. A successful login calls reset.
func (l *loginLimiter) reserve(email string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.attempts) > sweepAbove {
		for key, times := range l.attempts {
			if now.Sub(times[len(times)-1]) > loginWindow {
				delete(l.attempts, key)
			}
		}
	}

	recent := l.attempts[email][:0]
	for _, at := range l.attempts[email] {
		if now.Sub(at) <= loginWindow {
			recent = append(recent, at)
		}
	}
	allowed := len(recent) < maxLoginFailures
	if allowed {
		recent = append(recent, now)
	}
	l.attempts[email] = recent
	return allowed
}

func (l *loginLimiter) reset(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, email)
}
