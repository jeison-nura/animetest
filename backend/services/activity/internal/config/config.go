package config

import (
	"errors"
	"os"
)

type Config struct {
	Port        string
	DatabaseURL string
	NatsURL     string
}

func Load() Config {
	return Config{
		Port:        envOr("PORT", "8083"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		NatsURL:     os.Getenv("NATS_URL"),
	}
}

func (c Config) Validate() error {
	if c.Port == "" {
		return errors.New("PORT is required")
	}
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.NatsURL == "" {
		return errors.New("NATS_URL is required")
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
