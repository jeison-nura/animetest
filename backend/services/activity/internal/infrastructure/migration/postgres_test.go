package migration

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	appmigration "mnglib/activity/internal/migration"
)

func TestPostgresRunnerExecutesMigrationTransactionally(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}
	defer db.Close()

	migrationDir := t.TempDir()
	migrationName := "0001_init.up.sql"
	migrationSQL := "CREATE TABLE sample (id bigint PRIMARY KEY);\n"
	if err := os.WriteFile(filepath.Join(migrationDir, migrationName), []byte(migrationSQL), 0o600); err != nil {
		t.Fatalf("write migration: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(schemaVersionTable)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`)).
		WithArgs(migrationName).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(migrationSQL)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO schema_migrations (version) VALUES ($1)`)).
		WithArgs(migrationName).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	runner := NewPostgresRunner(db)
	if err := runner.Run(context.Background(), appmigration.Options{Dir: migrationDir}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
