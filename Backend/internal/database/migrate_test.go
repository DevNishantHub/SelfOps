package database

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"testing/fstest"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL tests")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	// Use a private schema so tests never touch real tables.
	schema := "migrate_test_" + t.Name()
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = sql.Open("pgx", url+"&search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE")
		db.Close()
	})
	return db
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateAppliesOnceAndInOrder(t *testing.T) {
	db := openTestDB(t)
	files := fstest.MapFS{
		"0002_second.sql": {Data: []byte("ALTER TABLE things ADD COLUMN extra TEXT;")},
		"0001_first.sql":  {Data: []byte("CREATE TABLE things (id INT);")},
		"notes.txt":       {Data: []byte("ignored")},
	}
	for i := 0; i < 2; i++ { // the second run must be a no-op
		if err := Migrate(context.Background(), db, files); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
	if n := count(t, db, "SELECT count(*) FROM schema_migrations"); n != 2 {
		t.Fatalf("recorded migrations = %d, want 2", n)
	}
	if n := count(t, db, "SELECT count(*) FROM information_schema.columns WHERE table_name='things' AND column_name='extra'"); n != 1 {
		t.Fatal("second migration did not run after the first")
	}
}

func TestFailedMigrationRollsBackOnlyItself(t *testing.T) {
	db := openTestDB(t)
	files := fstest.MapFS{
		"0001_ok.sql":   {Data: []byte("CREATE TABLE kept (id INT);")},
		"0002_bad.sql":  {Data: []byte("CREATE TABLE half (id INT); SELECT * FROM does_not_exist;")},
		"0003_skip.sql": {Data: []byte("CREATE TABLE never (id INT);")},
	}
	if err := Migrate(context.Background(), db, files); err == nil {
		t.Fatal("expected the broken migration to fail")
	}
	exists := func(table string) int {
		return count(t, db, "SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name='"+table+"'")
	}
	if exists("kept") != 1 {
		t.Fatal("an earlier, successful migration must stay applied")
	}
	if exists("half") != 0 || exists("never") != 0 {
		t.Fatal("the failing migration must leave nothing behind, and later ones must not run")
	}
	if n := count(t, db, "SELECT count(*) FROM schema_migrations"); n != 1 {
		t.Fatalf("recorded migrations = %d, want 1", n)
	}
}
