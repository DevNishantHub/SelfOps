package main

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DevNishantHub/SelfOps/Backend/internal/auth"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/health"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("could not load .env; check file permissions and syntax")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	login := auth.New(os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("AUTH_ALLOWED_EMAIL"), os.Getenv("JWT_SECRET"))
	if login == nil {
		log.Print("Auth unavailable. Check GOOGLE_CLIENT_ID, AUTH_ALLOWED_EMAIL and JWT_SECRET")
	}
	mux.HandleFunc("POST /auth/google", login.Login)
	mux.HandleFunc("GET /auth/client-id", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if login == nil {
			http.Error(w, "Google sign-in configuration unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(os.Getenv("GOOGLE_CLIENT_ID")))
	})
	mux.HandleFunc("GET /health", health.Check)
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Print("DATABASE_URL is unset; database readiness will report unavailable")
		mux.HandleFunc("GET /health/ready", health.Ready(nil))
	} else {
		db, err := sql.Open("pgx", databaseURL)
		if err != nil {
			log.Fatal("could not initialize PostgreSQL; check DATABASE_URL")
		}
		defer db.Close()
		mux.HandleFunc("GET /health/ready", health.Ready(db.PingContext))

		// Create or update tables, then expose the HabTrack API.
		migrateCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = database.Migrate(migrateCtx, db, migrations.Files)
		cancel()
		if err != nil {
			log.Fatalf("database migration failed: %v", err)
		}
		private := http.NewServeMux()
		habtrack.NewHandler(habtrack.NewPostgresStore(db)).Register(private)
		mux.Handle("/habtrack/", login.Protect(private))
	}

	server := &http.Server{
		Addr:              "127.0.0.1:" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("SelfOps API listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
