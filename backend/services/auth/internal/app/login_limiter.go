package app

import (
	"context"
	"sync"
	"time"
)

const (
	// One address gets few guesses, so it cannot lock the owner out from elsewhere.
	maxLoginFailures = 10
	// All addresses together: bounds distributed guessing.
	maxAccountFailures = 100
	loginWindow        = 15 * time.Minute
	maxTrackedKeys     = 100_000
)

type clientIPKey struct{}

// WithClientIP records the address a request came from, for login limiting.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}

// loginLimiter bounds password guessing.
// shortcut: counts live in this process; move them to Postgres when Auth runs more than one instance.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	swept    time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

// reserve counts the attempt before the password is checked, so parallel
// requests cannot slip past the limit. A successful login calls reset.
func (l *loginLimiter) reserve(email, ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.swept) > loginWindow {
		for key, times := range l.attempts {
			if len(times) == 0 || now.Sub(times[len(times)-1]) > loginWindow {
				delete(l.attempts, key)
			}
		}
		l.swept = now
	}

	pair := email + " " + ip
	account, address := l.recent(email, now), l.recent(pair, now)
	// A refused attempt is not counted, so a blocked address cannot fill the account total.
	if len(account) >= maxAccountFailures || len(address) >= maxLoginFailures {
		return false
	}
	l.store(email, append(account, now))
	l.store(pair, append(address, now))
	return true
}

func (l *loginLimiter) recent(key string, now time.Time) []time.Time {
	times := l.attempts[key]
	for len(times) > 0 && now.Sub(times[0]) > loginWindow {
		times = times[1:]
	}
	return times
}

func (l *loginLimiter) store(key string, times []time.Time) {
	if _, known := l.attempts[key]; !known && len(l.attempts) >= maxTrackedKeys {
		for victim := range l.attempts { // map order is random
			delete(l.attempts, victim)
			break
		}
	}
	l.attempts[key] = times
}

// release forgets an attempt that never got to check the password.
func (l *loginLimiter) release(email, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range []string{email, email + " " + ip} {
		if times := l.attempts[key]; len(times) > 0 {
			l.attempts[key] = times[:len(times)-1]
		}
	}
}

func (l *loginLimiter) reset(email, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, email)
	delete(l.attempts, email+" "+ip)
}
