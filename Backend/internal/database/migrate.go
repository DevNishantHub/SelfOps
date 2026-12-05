// Package database holds small PostgreSQL helpers shared by all features.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// Migrate applies every .sql file in files that has not been applied yet.
// Applied file names are remembered in the schema_migrations table, so calling
// Migrate on every start-up is safe. The batch runs inside one transaction:
// a failing file changes nothing and stops the process of applying later files.
func Migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful Commit

	// Serialize bootstrap and migration bookkeeping across API instances.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(735120041)"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names) // numeric prefixes make name order = apply order

	for _, name := range names {
		if err := applyOne(ctx, tx, files, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return tx.Commit()
}

// applyOne runs a single migration file unless it was already applied.
func applyOne(ctx context.Context, tx *sql.Tx, files fs.FS, name string) error {
	var done bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
		return err
	}
	if done {
		return nil
	}

	body, err := fs.ReadFile(files, name)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (name) VALUES ($1)`, strings.TrimSpace(name)); err != nil {
		return err
	}
	return nil
}
