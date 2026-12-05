// Package database holds small PostgreSQL helpers shared by all features.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
)

// migrationLockID is the PostgreSQL advisory lock that serialises migrations
// across API instances starting at the same time.
const migrationLockID = 735120041

// Migrate applies every .sql file in files that has not been applied yet, in
// file-name order. Applied names are remembered in the schema_migrations
// table, so calling Migrate on every start-up is safe.
//
// Each file runs in its own transaction: a failing file changes nothing and
// stops later files from being applied, while earlier files stay applied.
// Migrations are forward-only (there are no down files), and statements that
// cannot run inside a transaction, such as CREATE INDEX CONCURRENTLY, are not
// supported.
func Migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	// A dedicated connection holds the advisory lock for the whole run.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return fmt.Errorf("take migration lock: %w", err)
	}
	defer func() {
		// Use a fresh context so the lock is released even if ctx was cancelled.
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLockID)
	}()

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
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
		if err := applyOne(ctx, conn, files, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

// applyOne runs a single migration file unless it was already applied.
func applyOne(ctx context.Context, conn *sql.Conn, files fs.FS, name string) error {
	var done bool
	if err := conn.QueryRowContext(ctx,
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

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful Commit

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit()
}
