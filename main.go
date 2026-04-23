package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/capstone/cimb-niaga/internal/db"
	"github.com/capstone/cimb-niaga/internal/handler"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	// Load .env file jika ada
	_ = godotenv.Load()

	// Setup koneksi database
	ctx := context.Background()
	pool, err := db.NewPool(ctx)
	if err != nil {
		log.Fatalf("Gagal koneksi ke database: %v", err)
	}
	defer pool.Close()

	log.Println("Koneksi database berhasil")

	// Setup router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	// Health check
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"status":"ok","version":"baseline-v1"}`)
	})

	// Prometheus metrics endpoint
	r.Handle("/metrics", promhttp.Handler())

	// API routes (BASELINE - langsung hit DB, tanpa cache/queue)
	h := handler.NewHandler(pool)
	r.Route("/api/v1", func(r chi.Router) {
		// Account endpoints
		r.Get("/accounts/{id}/balance", h.GetBalance)
		r.Get("/accounts/{id}", h.GetAccount)

		// Transaction endpoints
		r.Post("/transactions", h.CreateTransaction)
		r.Get("/transactions/{id}", h.GetTransaction)
		r.Get("/accounts/{id}/transactions", h.GetAccountTransactions)
	})

	port := getEnv("PORT", "8080")
	log.Printf("Server baseline berjalan di port %s", port)
	log.Printf("Mode: BASELINE (tanpa cache, tanpa queue, direct DB)")

	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("Server gagal: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
