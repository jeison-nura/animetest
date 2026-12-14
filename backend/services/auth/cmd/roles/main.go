// Command roles is restricted operator tooling; it is not exposed by the API.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"mnglib/auth/internal/app"
	"mnglib/auth/internal/infrastructure/cli"
	"mnglib/auth/internal/infrastructure/postgres"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("role change recorded")
}

func run(ctx context.Context, args []string) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("connect to Auth database: %w", err)
	}
	defer pool.Close()
	return cli.Run(ctx, args, app.NewRoleAdministration(postgres.NewRoleRepo(pool)))
}
