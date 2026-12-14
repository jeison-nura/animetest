package config

import "testing"

func TestValidate_MissingPort(t *testing.T) {
	cfg := Config{AuthServiceURL: "http://auth:8081", RateLimitPerSecond: 10, RateLimitBurst: 200, BodyLimitMB: 10}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for missing PORT")
	}
}

func TestValidate_MissingAuthURL(t *testing.T) {
	cfg := Config{Port: "8080", RateLimitPerSecond: 10, RateLimitBurst: 200, BodyLimitMB: 10}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for missing AUTH_SERVICE_URL")
	}
}

func TestValidate_NegativeRateLimit(t *testing.T) {
	cfg := Config{Port: "8080", AuthServiceURL: "http://auth:8081", RateLimitPerSecond: -1, RateLimitBurst: 200, BodyLimitMB: 10}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for negative RATE_LIMIT_PER_SECOND")
	}
}

func TestValidate_NegativeBodyLimit(t *testing.T) {
	cfg := Config{Port: "8080", AuthServiceURL: "http://auth:8081", RateLimitPerSecond: 10, RateLimitBurst: 200, BodyLimitMB: 0}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for zero BODY_LIMIT_MB")
	}
}

func TestValidate_Success(t *testing.T) {
	cfg := Config{Port: "8080", AuthServiceURL: "http://auth:8081", RateLimitPerSecond: 10, RateLimitBurst: 200, BodyLimitMB: 10}
	if err := cfg.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRateLimitDefaults(t *testing.T) {
	t.Setenv("RATE_LIMIT_PER_SECOND", "")
	t.Setenv("RATE_LIMIT_BURST", "")

	cfg := Load()

	if cfg.RateLimitPerSecond != 10 || cfg.RateLimitBurst != 200 {
		t.Errorf("rate = %d/s, burst = %d", cfg.RateLimitPerSecond, cfg.RateLimitBurst)
	}
}
