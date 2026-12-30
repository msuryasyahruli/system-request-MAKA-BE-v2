package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

//go:embed demo.sql
var demoCatalog string

func SeedDemo(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, demoCatalog)
	return err
}

// Migrate applies each numbered SQL file once. An advisory lock prevents two
// concurrent releases from applying the same migration.
func Migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		SELECT pg_advisory_xact_lock(718020226);
		CREATE SCHEMA IF NOT EXISTS maka;
		REVOKE ALL ON SCHEMA maka FROM PUBLIC;
		CREATE TABLE IF NOT EXISTS maka.schema_migrations (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return err
	}
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, file := range files {
		var applied bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM maka.schema_migrations WHERE name=$1)", file.Name()).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		script, err := migrationFiles.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("migration %s: %w", file.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO maka.schema_migrations(name) VALUES ($1)", file.Name()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
