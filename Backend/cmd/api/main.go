package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"github.com/DevNishantHub/SelfOps/Backend/internal/health"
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
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("SelfOps API listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
