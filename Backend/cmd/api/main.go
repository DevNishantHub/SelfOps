package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/health"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health.Check)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("SelfOps API listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
