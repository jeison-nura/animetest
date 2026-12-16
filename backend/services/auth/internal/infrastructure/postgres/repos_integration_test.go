//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mnglib/auth/internal/app"
	"mnglib/auth/internal/domain"
	"mnglib/auth/internal/infrastructure/cli"
	internalhttp "mnglib/auth/internal/infrastructure/http"
	"mnglib/auth/internal/infrastructure/postgres"
)

type integrationHasher struct{}

func (integrationHasher) Hash(context.Context, string) (string, error) {
	return "hashed", nil
}
func (integrationHasher) Verify(context.Context, string, string) (bool, error) {
	return true, nil
}

type integrationIssuer struct{}

func (integrationIssuer) Issue(context.Context, domain.AccessTokenClaims) (string, time.Time, error) {
	return "test-access-token", time.Now().Add(15 * time.Minute), nil
}
func (integrationIssuer) JWKSJSON() []byte { return []byte(`{"keys":[]}`) }

func integrationService(t *testing.T) (*app.Service, *pgxpool.Pool, string) {
	t.Helper()
	url := os.Getenv("AUTH_TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("AUTH_TEST_DATABASE_URL must point to a dedicated test database")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	schema := fmt.Sprintf("identity_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA "`+schema+`"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(dropCtx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	for _, file := range []string{"0001_init.up.sql", "0002_roles.up.sql", "0003_role_audit.up.sql"} {
		migration, err := os.ReadFile("../../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range strings.Split(string(migration), ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err := pool.Exec(ctx, statement); err != nil {
				t.Fatalf("apply %s: %v", file, err)
			}
		}
	}

	users := postgres.NewUserRepo(pool)
	if err := users.Create(ctx, &domain.User{
		Email: "publisher@example.test", Username: "publisher",
		PasswordHash: "hashed", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	return app.NewService(users, postgres.NewRefreshRepo(pool), integrationHasher{},
		integrationIssuer{}, 15*time.Minute, time.Hour), pool, schema
}

func login(t *testing.T, svc *app.Service) domain.TokenPair {
	t.Helper()
	pair, err := svc.Login(t.Context(), "publisher@example.test", "password")
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func activeCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM refresh_tokens WHERE revoked_at IS NULL`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestRefreshReuseCommitsRevocationInPostgres(t *testing.T) {
	svc, pool, _ := integrationService(t)
	first := login(t, svc)
	other := login(t, svc)
	rotated, err := svc.Refresh(t.Context(), first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(t.Context(), first.RefreshToken); !errors.Is(err, domain.ErrRefreshReuse) {
		t.Fatalf("expected reuse error, got %v", err)
	}
	if count := activeCount(t, pool); count != 0 {
		t.Fatalf("expected all active sessions revoked in committed DB state, got %d", count)
	}
	for _, token := range []string{other.RefreshToken, rotated.RefreshToken} {
		if _, err := svc.Refresh(t.Context(), token); err == nil {
			t.Fatal("revoked refresh token issued a successor")
		}
	}
}

func TestConcurrentRefreshCannotIssueTwoLiveSuccessors(t *testing.T) {
	svc, pool, _ := integrationService(t)
	original := login(t, svc)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Refresh(context.Background(), original.RefreshToken)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	reuses := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, domain.ErrRefreshReuse):
			reuses++
		default:
			t.Fatalf("unexpected concurrent refresh error: %v", err)
		}
	}
	if successes != 1 || reuses != 1 {
		t.Fatalf("expected one success and one reuse, got %d successes and %d reuses", successes, reuses)
	}
	if count := activeCount(t, pool); count != 0 {
		t.Fatalf("reuse must revoke the successor, got %d active tokens", count)
	}
}

func TestLogoutRevokesSessionInPostgres(t *testing.T) {
	svc, pool, _ := integrationService(t)
	pair := login(t, svc)
	if err := svc.Logout(t.Context(), pair.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if count := activeCount(t, pool); count != 0 {
		t.Fatalf("expected logout to revoke refresh token, got %d active", count)
	}
}

func TestRolesAreAbsentForRegisteredMemberAndRestrictStoredValues(t *testing.T) {
	svc, pool, _ := integrationService(t)
	if _, err := svc.Register(t.Context(), "member@example.test", "member", "password123"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM user_roles`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("registration must not assign elevated roles; got %d", count)
	}
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO user_roles (user_id, role, granted_by)
		SELECT id, 'member', 'operator:test' FROM users WHERE email = 'member@example.test'`); err == nil {
		t.Fatal("member must be the implicit role, not an assignable elevated role")
	}
}

func TestElevatedRolesCanBeReadAndRevokedInPostgres(t *testing.T) {
	_, pool, _ := integrationService(t)
	var userID string
	if err := pool.QueryRow(t.Context(), `
		SELECT id FROM users WHERE email = 'publisher@example.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	roles := postgres.NewRoleRepo(pool)
	current, err := roles.ListForUser(t.Context(), userID)
	if err != nil || len(current) != 0 {
		t.Fatalf("expected member without elevated roles, got %v, %v", current, err)
	}
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO user_roles (user_id, role, granted_by) VALUES ($1, 'publisher', 'operator:test')`, userID); err != nil {
		t.Fatal(err)
	}
	current, err = roles.ListForUser(t.Context(), userID)
	if err != nil || len(current) != 1 || current[0] != domain.RolePublisher {
		t.Fatalf("expected publisher role from DB, got %v, %v", current, err)
	}
	if _, err := pool.Exec(t.Context(), `
		DELETE FROM user_roles WHERE user_id = $1 AND role = 'publisher'`, userID); err != nil {
		t.Fatal(err)
	}
	current, err = roles.ListForUser(t.Context(), userID)
	if err != nil || len(current) != 0 {
		t.Fatalf("expected revocation visible on next read, got %v, %v", current, err)
	}
}

func TestRoleChangesAreAuditedAtomically(t *testing.T) {
	_, pool, _ := integrationService(t)
	var userID string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'publisher@example.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRoleRepo(pool)
	if err := repo.Grant(t.Context(), userID, domain.RolePublisher, "operator:alice"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Grant(t.Context(), userID, domain.RolePublisher, "operator:alice"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Revoke(t.Context(), userID, domain.RolePublisher, "operator:bob"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Revoke(t.Context(), userID, domain.RolePublisher, "operator:bob"); err != nil {
		t.Fatal(err)
	}
	roles, err := repo.ListForUser(t.Context(), userID)
	if err != nil || len(roles) != 0 {
		t.Fatalf("revoked role must disappear from the next lookup, got %v, %v", roles, err)
	}
	rows, err := pool.Query(t.Context(), `
		SELECT action, operator_id FROM role_events WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var events [][2]string
	for rows.Next() {
		var action, operator string
		if err := rows.Scan(&action, &operator); err != nil {
			t.Fatal(err)
		}
		events = append(events, [2]string{action, operator})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != [2]string{"grant", "operator:alice"} ||
		events[1] != [2]string{"revoke", "operator:bob"} {
		t.Fatalf("expected one audit event per actual change, got %v", events)
	}
}

func TestGrantRollsBackWhenAuditWriteFails(t *testing.T) {
	_, pool, _ := integrationService(t)
	var userID string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'publisher@example.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `DROP TABLE role_events`); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRoleRepo(pool)
	if err := repo.Grant(t.Context(), userID, domain.RoleAdmin, "operator:alice"); err == nil {
		t.Fatal("grant must fail when audit event cannot be persisted")
	}
	roles, err := repo.ListForUser(t.Context(), userID)
	if err != nil || len(roles) != 0 {
		t.Fatalf("grant must roll back with its audit event, got roles %v, %v", roles, err)
	}
}

func TestOperatorCommandPersistsGrantAndRevoke(t *testing.T) {
	_, pool, _ := integrationService(t)
	var userID string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'publisher@example.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	command := app.NewRoleAdministration(postgres.NewRoleRepo(pool))
	for _, action := range []string{"grant", "revoke"} {
		if err := cli.Run(t.Context(), []string{
			action, "--user-id", userID, "--role", "admin", "--operator-id", "ops:alice",
		}, command); err != nil {
			t.Fatal(err)
		}
	}
	roles, err := postgres.NewRoleRepo(pool).ListForUser(t.Context(), userID)
	if err != nil || len(roles) != 0 {
		t.Fatalf("role must be revoked immediately, got %v, %v", roles, err)
	}
	var events int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM role_events WHERE user_id = $1`, userID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 2 {
		t.Fatalf("expected both operator actions audited, got %d", events)
	}
}

func TestAuthenticatedRoleEndpointSeesImmediateRevocation(t *testing.T) {
	_, pool, _ := integrationService(t)
	var userID string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM users WHERE email = 'publisher@example.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRoleRepo(pool)
	checker := app.NewRoleChecker(repo)
	handler := internalhttp.NewRoleHandler(checker, "test-service-credential")
	requestRole := func() (int, string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/internal/roles/check",
			strings.NewReader(fmt.Sprintf(`{"userId":%q,"role":"publisher"}`, userID)))
		request.Header.Set("Authorization", "Bearer test-service-credential")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code, response.Body.String()
	}
	if err := repo.Grant(t.Context(), userID, domain.RolePublisher, "ops:alice"); err != nil {
		t.Fatal(err)
	}
	if code, body := requestRole(); code != http.StatusOK || !strings.Contains(body, `"allowed":true`) {
		t.Fatalf("granted publisher must be allowed, got %d %s", code, body)
	}
	if err := repo.Revoke(t.Context(), userID, domain.RolePublisher, "ops:alice"); err != nil {
		t.Fatal(err)
	}
	if code, body := requestRole(); code != http.StatusOK || !strings.Contains(body, `"allowed":false`) {
		t.Fatalf("revoked publisher must be denied immediately, got %d %s", code, body)
	}
}
