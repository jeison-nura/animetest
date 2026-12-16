package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mnglib/auth/internal/app"
	"mnglib/auth/internal/config"
	authhttp "mnglib/auth/internal/infrastructure/http"
	internalhttp "mnglib/auth/internal/infrastructure/http"
	authmigration "mnglib/auth/internal/infrastructure/migration"
	"mnglib/auth/internal/infrastructure/postgres"
	"mnglib/auth/internal/infrastructure/security"
	appmigration "mnglib/auth/internal/migration"
	"mnglib/auth/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		logger.Error("config validation failed", "error", err)
		os.Exit(1)
	}
	roleToken, err := serviceRoleToken()
	if err != nil {
		logger.Error("internal role configuration failed", "error", err)
		os.Exit(1)
	}
	browserConfig, err := browserSessionConfig(cfg.RefreshTokenTTL)
	if err != nil {
		logger.Error("browser session configuration failed", "error", err)
		os.Exit(1)
	}
	issuer, err := serviceSigningKeys(cfg.AccessTokenTTL)
	if err != nil {
		logger.Error("persistent signing key setup failed", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		logger.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	runner := authmigration.NewPostgresRunner(pool)
	if err := runner.Run(ctx, appmigration.Options{FS: migrations.FS, Embedded: true}); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}
	logger.Info("migrations applied")

	service := app.NewService(
		postgres.NewUserRepo(pool),
		postgres.NewRefreshRepo(pool),
		security.NewArgon2Hasher(),
		issuer,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
	)

	router := http.NewServeMux()
	browser, err := internalhttp.NewBrowserHandler(service, browserConfig)
	if err != nil {
		logger.Error("browser session setup failed", "error", err)
		os.Exit(1)
	}
	router.Handle("POST /internal/roles/check",
		internalhttp.NewRoleHandler(app.NewRoleChecker(postgres.NewRoleRepo(pool)), roleToken))
	router.HandleFunc("POST /auth/browser/login", browser.Login)
	router.HandleFunc("POST /auth/browser/refresh", browser.Refresh)
	router.HandleFunc("POST /auth/browser/logout", browser.Logout)
	router.Handle("/", authhttp.NewRouter(authhttp.NewHandler(service)))
	handler := authhttp.LoggingMiddleware(logger, authhttp.RecoverMiddleware(logger, internalhttp.ClientIPMiddleware(router)))

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("auth service listening", "port", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func serviceRoleToken() (string, error) {
	token := os.Getenv("SERVICE_ROLE_TOKEN")
	if token == "" {
		return "", fmt.Errorf("SERVICE_ROLE_TOKEN is required")
	}
	return token, nil
}

func browserSessionConfig(refreshTTL time.Duration) (internalhttp.BrowserConfig, error) {
	cfg := internalhttp.BrowserConfig{
		WebOrigin:         os.Getenv("WEB_ORIGIN"),
		RefreshTTL:        refreshTTL,
		InsecureLocalhost: os.Getenv("AUTH_INSECURE_LOCAL_COOKIES") == "1",
	}
	return cfg, cfg.Validate()
}

func serviceSigningKeys(accessTTL time.Duration) (*security.RSAIssuer, error) {
	privateKey, err := security.LoadPrivateKey(os.Getenv("AUTH_PRIVATE_KEY_FILE"))
	if err != nil {
		return nil, err
	}
	var paths []string
	if value := os.Getenv("AUTH_PREVIOUS_PUBLIC_KEY_FILES"); value != "" {
		paths = strings.Split(value, ",")
	}
	previous, err := security.LoadPreviousPublicKeys(paths)
	if err != nil {
		return nil, err
	}
	return security.NewRSAIssuerWithPrevious(privateKey, previous, accessTTL), nil
}

func connectWithRetry(ctx context.Context, url string, logger *slog.Logger) (*pgxpool.Pool, error) {
	var pool *pgxpool.Pool
	var err error

	for attempt := 1; attempt <= 10; attempt++ {
		pool, err = pgxpool.New(ctx, url)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				err = pingErr
			}
		}
		logger.Warn("database not ready, retrying", "attempt", attempt, "error", err)
		time.Sleep(2 * time.Second)
	}

	return nil, fmt.Errorf("database unreachable: %w", err)
}
