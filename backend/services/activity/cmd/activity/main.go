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

	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"mnglib/activity/internal/config"
	activityhttp "mnglib/activity/internal/infrastructure/http"
	activitymigration "mnglib/activity/internal/infrastructure/migration"
	activitynats "mnglib/activity/internal/infrastructure/nats"
	"mnglib/activity/internal/infrastructure/postgres"
	appmigration "mnglib/activity/internal/migration"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		logger.Error("config validation failed", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	db, sqlDB, err := connectWithRetry(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	runner := activitymigration.NewPostgresRunner(sqlDB)
	if err := runner.Run(ctx, appmigration.Options{Dir: "migrations"}); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}
	logger.Info("migrations applied")

	repo := postgres.NewRepo(db)
	go activitynats.Consume(ctx, cfg.NatsURL, repo, logger)
	handler := activityhttp.NewHandler(repo, time.Now)
	router := activityhttp.NewRouter(handler)
	protected := activityhttp.WithUserID(router)
	mux := http.NewServeMux()
	mux.Handle("/", protected)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("activity service listening", "port", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func connectWithRetry(ctx context.Context, url string, logger *slog.Logger) (*gorm.DB, *sql.DB, error) {
	var db *gorm.DB
	var sqlDB *sql.DB
	var err error

	for attempt := 1; attempt <= 10; attempt++ {
		db, err = gorm.Open(gormpostgres.Open(url), &gorm.Config{DisableAutomaticPing: true})
		if err == nil {
			sqlDB, err = db.DB()
			if err == nil {
				sqlDB.SetMaxOpenConns(20)
				sqlDB.SetMaxIdleConns(5)
				sqlDB.SetConnMaxLifetime(30 * time.Minute)
				sqlDB.SetConnMaxIdleTime(5 * time.Minute)

				if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
					return db, sqlDB, nil
				} else {
					err = pingErr
				}
				_ = sqlDB.Close()
			} else {
				logger.Warn("database pool initialization failed", "attempt", attempt, "error", err)
			}
		}
		logger.Warn("database not ready, retrying", "attempt", attempt, "error", err)
		time.Sleep(2 * time.Second)
	}

	return nil, nil, fmt.Errorf("database unreachable: %w", err)
}
