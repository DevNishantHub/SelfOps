// Command api runs the SelfOps HTTP API (and, when STATIC_DIR is set, serves the
// built frontend too).
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"github.com/DevNishantHub/SelfOps/Backend/internal/auth"
	"github.com/DevNishantHub/SelfOps/Backend/internal/chat"
	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/health"
	"github.com/DevNishantHub/SelfOps/Backend/internal/httpx"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// defaultGeminiModel is a free-tier model; change it with GEMINI_MODEL when
// Google retires it (see https://ai.google.dev/gemini-api/docs/models).
const defaultGeminiModel = "gemini-3.5-flash-lite"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// env returns the value of an environment variable, or fallback when it is empty.
func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// envInt reads a positive integer environment variable, or returns fallback.
func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(env(key, "")); err == nil && n > 0 {
		return n
	}
	return fallback
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not load .env; check file permissions and syntax")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	// AUTH_ALLOWED_EMAIL is the admin: the only account that can open the admin
	// page and give other Gmail addresses access.
	adminEmail := auth.NormalizeEmail(os.Getenv("AUTH_ALLOWED_EMAIL"))
	secret := os.Getenv("JWT_SECRET")

	mux := http.NewServeMux()
	var login *auth.Service                      // set below once the user directory exists
	limiter := httpx.NewLimiter(10, time.Minute) // sign-in attempts per client per minute
	limiter.TrustProxy = env("TRUST_PROXY", "") == "1"
	// login is nil until the user directory is ready; a nil *auth.Service
	// answers every request with "authentication unavailable".
	mux.Handle("POST /auth/google", limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { login.Login(w, r) })))
	mux.HandleFunc("POST /auth/refresh", func(w http.ResponseWriter, r *http.Request) { login.Refresh(w, r) })
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) { login.Logout(w, r) })
	mux.HandleFunc("GET /auth/client-id", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if login == nil {
			http.Error(w, "Google sign-in configuration unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(clientID))
	})
	mux.HandleFunc("GET /health", health.Check)

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Print("DATABASE_URL is unset; database readiness will report unavailable")
		mux.HandleFunc("GET /health/ready", health.Ready(nil))
		unavailable := func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		}
		log.Print("Auth unavailable without a database: the allow-list of users is stored there")
		mux.HandleFunc("/account/", unavailable)
		mux.HandleFunc("/habtrack/", unavailable)
		mux.HandleFunc("/fintrack/", unavailable)
		mux.HandleFunc("/chat/", unavailable)
	} else {
		db, err := sql.Open("pgx", databaseURL)
		if err != nil {
			return errors.New("could not initialize PostgreSQL; check DATABASE_URL")
		}
		defer db.Close()
		db.SetMaxOpenConns(10)
		db.SetConnMaxLifetime(30 * time.Minute)
		mux.HandleFunc("GET /health/ready", health.Ready(db.PingContext))

		// Wait briefly for the database (it may still be starting), then create
		// or update the tables.
		if err := waitForDB(ctx, db, 20*time.Second); err != nil {
			return fmt.Errorf("database not reachable: %w", err)
		}
		migrateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err = database.Migrate(migrateCtx, db, migrations.Files)
		cancel()
		if err != nil {
			return fmt.Errorf("database migration failed: %w", err)
		}

		// The admin (AUTH_ALLOWED_EMAIL) always exists; records saved before
		// accounts existed are handed to them on first start.
		userStore := users.NewPostgresStore(db)
		if auth.ValidEmail(adminEmail) {
			ensureCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			_, err := userStore.EnsureAdmin(ensureCtx, adminEmail)
			cancel()
			if err != nil {
				return fmt.Errorf("could not set up the admin account: %w", err)
			}
			login = auth.New(clientID, adminEmail, secret, userStore)
		}
		if login == nil {
			log.Print("Auth unavailable. Check GOOGLE_CLIENT_ID, AUTH_ALLOWED_EMAIL and JWT_SECRET")
		}

		accountMux := http.NewServeMux()
		users.NewHandler(userStore).Register(accountMux)
		mux.Handle("/account/", login.Protect(accountMux))

		store := habtrack.NewPostgresStore(db)
		go store.RunRepeater(ctx, time.Minute, time.Now) // starts new occurrences of repeating tasks
		private := http.NewServeMux()
		habtrack.NewHandler(store).Register(private)
		mux.Handle("/habtrack/", login.Protect(private))

		financeStore := fintrack.NewPostgresStore(db)
		financePrivate := http.NewServeMux()
		fintrack.NewHandler(financeStore).Register(financePrivate)
		mux.Handle("/fintrack/", login.Protect(httpx.Once(db, financePrivate)))

		// Chat agent: needs a Gemini API key; without one, /chat/status says it is off.
		chatHandler := &chat.Handler{Model: env("GEMINI_MODEL", defaultGeminiModel)}
		if key := env("GEMINI_API_KEY", ""); key != "" {
			chatHandler.Agent = &chat.Agent{
				// RPM guards the free Gemini quota: one chat message can use several calls.
				Client: &chat.Client{APIKey: key, Model: chatHandler.Model, RPM: envInt("GEMINI_RPM", 10)},
				Store:  store,
				// FinTrack reads and validated ledger writes.
				Finance: financeStore,
			}
		} else {
			log.Print("GEMINI_API_KEY is unset; the chat agent is disabled")
		}
		chatMux := http.NewServeMux()
		chatHandler.Register(chatMux)
		// Messages per minute; Client.RPM separately caps the model calls they make.
		// OnceRetryable: a chat message that fails with a server error saved nothing
		// (partial work is reported inside a 200 reply), so the same key may retry.
		chatLimiter := httpx.NewLimiter(12, time.Minute)
		chatLimiter.TrustProxy = limiter.TrustProxy
		mux.Handle("/chat/", login.Protect(chatLimiter.Middleware(httpx.OnceRetryable(db, chatMux))))
	}

	var handler http.Handler = httpx.FrontendOnly(mux)
	if dir := env("STATIC_DIR", ""); dir != "" {
		root := http.NewServeMux()
		for _, path := range []string{"/auth/", "/account/", "/habtrack/", "/fintrack/", "/chat/", "/health", "/health/"} {
			root.Handle(path, handler)
		}
		root.Handle("/", httpx.SPA(dir))
		handler = root
		log.Printf("serving frontend from %s", dir)
	}

	server := &http.Server{
		Addr:              env("BIND_ADDR", "127.0.0.1") + ":" + env("PORT", "8080"),
		Handler:           httpx.Chain(handler, httpx.RequestID(), httpx.Recover(), httpx.Logger(), httpx.SecurityHeaders()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("SelfOps API listening on %s", server.Addr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Print("shutting down")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

// waitForDB pings the database until it answers or the timeout passes.
func waitForDB(ctx context.Context, db *sql.DB, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		err := db.PingContext(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(500 * time.Millisecond):
		}
	}
}
