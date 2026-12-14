package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"gorm.io/gorm"

	"mnglib/content/internal/app"
	"mnglib/content/internal/config"
	"mnglib/content/internal/infrastructure/authclient"
	contenthttp "mnglib/content/internal/infrastructure/http"
	migration "mnglib/content/internal/infrastructure/migration"
	"mnglib/content/internal/infrastructure/nats"
	"mnglib/content/internal/infrastructure/postgres"
	"mnglib/content/internal/infrastructure/storage"
	appmigration "mnglib/content/internal/migration"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		logger.Error("config validation failed", "error", err)
		os.Exit(1)
	}
	roleClient, err := authclient.New(os.Getenv("AUTH_SERVICE_URL"), os.Getenv("SERVICE_ROLE_TOKEN"), nil)
	if err != nil {
		logger.Error("internal role configuration failed", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	db, sqlDB, err := connectWithRetry(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	runner := migration.NewPostgresRunner(sqlDB)
	if err := runner.Run(ctx, appmigration.Options{Dir: "migrations"}); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}
	logger.Info("migrations applied")

	natsConn, js, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		logger.Error("nats connection failed", "error", err)
		os.Exit(1)
	}
	defer natsConn.Drain()

	if err := nats.EnsureStream(js); err != nil {
		logger.Error("nats stream setup failed", "error", err)
		os.Exit(1)
	}
	logger.Info("nats connected")

	objectStore, err := storage.NewObjectStore(ctx, storage.StorageConfig{
		Provider:       cfg.StorageProvider,
		Endpoint:       cfg.StorageEndpoint,
		PublicEndpoint: cfg.StoragePublicEndpoint,
		Region:         cfg.StorageRegion,
		AccessKey:      cfg.StorageAccessKey,
		SecretKey:      cfg.StorageSecretKey,
		UsePathStyle:   cfg.StorageUsePathStyle,
		Bucket:         cfg.MediaBucket,
	})
	if err != nil {
		logger.Error("storage setup failed", "error", err)
		os.Exit(1)
	}

	service := app.NewService(
		postgres.NewSourceRepo(db),
		postgres.NewProviderRepo(db),
		postgres.NewJobRepo(db),
		objectStore,
		roleClient,
		app.Config{
			MediaBucket:    cfg.MediaBucket,
			PresignTTL:     cfg.PresignTTL,
			MaxUploadBytes: cfg.MaxUploadMB << 20,
		},
		logger,
	)

	go relayEvents(ctx, postgres.NewOutbox(db), nats.NewPublisher(js), logger)

	router := contenthttp.NewRouter(contenthttp.NewHandler(service))
	handler := contenthttp.LoggingMiddleware(contenthttp.RecoverMiddleware(logger, router))

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("content service listening", "port", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

// relayEvents publishes what the API and the worker stored in the outbox.
func relayEvents(ctx context.Context, outbox app.Outbox, sender app.EventSender, logger *slog.Logger) {
	for range time.Tick(time.Second) {
		if err := app.Relay(ctx, outbox, sender); err != nil {
			logger.Error("event relay failed, will retry", "error", err)
		}
	}
}

func connectWithRetry(ctx context.Context, url string, logger *slog.Logger) (*gorm.DB, *sql.DB, error) {
	var db *gorm.DB
	var sqlDB *sql.DB
	var err error

	for attempt := 1; attempt <= 10; attempt++ {
		db, sqlDB, err = postgres.Open(ctx, url)
		if err == nil {
			return db, sqlDB, nil
		}
		logger.Warn("database not ready, retrying", "attempt", attempt, "error", err)
		time.Sleep(2 * time.Second)
	}

	return nil, nil, fmt.Errorf("database unreachable: %w", err)
}
