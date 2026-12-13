// Package userstest has helpers for tests that need signed-in users.
package userstest

import (
	"context"
	"database/sql"
	"net/http"
	"testing"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users"
)

// Create inserts an active user and returns its ID.
func Create(t testing.TB, db *sql.DB, email string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := users.SeedDefaults(context.Background(), db, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Ctx returns a context that is signed in as user id.
func Ctx(id int64) context.Context { return userctx.With(context.Background(), id) }

// As wraps h so every request runs as user id, like auth.Protect would do.
func As(h http.Handler, id int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(userctx.With(r.Context(), id)))
	})
}
