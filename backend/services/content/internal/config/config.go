package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"mnglib/content/internal/app"
)

type Config struct {
	Port                  string
	DatabaseURL           string
	NatsURL               string
	StorageProvider       string
	StorageEndpoint       string
	StoragePublicEndpoint string
	StorageRegion         string
	StorageAccessKey      string
	StorageSecretKey      string
	StorageUsePathStyle   bool
	MaxUploadMB           int64
	MediaBucket           string
	PresignTTL            time.Duration
}

func Load() Config {
	return Config{
		Port:                  envOr("PORT", "8084"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		NatsURL:               envOr("NATS_URL", "nats://localhost:4222"),
		StorageProvider:       envOr("STORAGE_PROVIDER", "s3"),
		StorageEndpoint:       envOr("STORAGE_ENDPOINT", "http://localhost:9000"),
		StoragePublicEndpoint: os.Getenv("STORAGE_PUBLIC_ENDPOINT"),
		StorageRegion:         envOr("STORAGE_REGION", "us-east-1"),
		StorageAccessKey:      os.Getenv("STORAGE_ACCESS_KEY"),
		StorageSecretKey:      os.Getenv("STORAGE_SECRET_KEY"),
		StorageUsePathStyle:   envOr("STORAGE_PATH_STYLE", "true") == "true",
		MediaBucket:           envOr("MEDIA_BUCKET", "media"),
		PresignTTL:            envDuration("PRESIGN_TTL", time.Hour),
		MaxUploadMB:           envInt("MAX_UPLOAD_MB", 1024),
	}
}

func (c Config) Validate() error {
	if c.Port == "" {
		return errors.New("PORT is required")
	}
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	provider := strings.ToLower(c.StorageProvider)
	if !app.IsSupportedStorageProvider(provider) {
		return fmt.Errorf("unsupported STORAGE_PROVIDER %q (supported: %s)",
			c.StorageProvider, strings.Join(app.SupportedStorageProviders, ", "))
	}

	if provider != "s3" && c.StorageEndpoint == "" {
		return fmt.Errorf("STORAGE_ENDPOINT is required for %s provider", provider)
	}
	if c.StorageAccessKey == "" || c.StorageSecretKey == "" {
		return errors.New("STORAGE_ACCESS_KEY and STORAGE_SECRET_KEY are required")
	}
	if c.MediaBucket == "" {
		return errors.New("MEDIA_BUCKET is required")
	}
	if c.PresignTTL <= 0 {
		return errors.New("PRESIGN_TTL must be positive")
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int64) int64 {
	parsed, err := strconv.ParseInt(os.Getenv(key), 10, 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		log.Printf("invalid %s=%q, using default %s", key, value, fallback)
		return fallback
	}
	return duration
}
