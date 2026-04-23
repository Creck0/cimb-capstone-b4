package db

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool membuat koneksi pool ke PostgreSQL
// Pada mode baseline ini langsung ke primary tanpa PgBouncer
func NewPool(ctx context.Context) (*pgxpool.Pool, error) {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "cimb_user")
	password := getEnv("DB_PASSWORD", "cimb_pass")
	dbname := getEnv("DB_NAME", "cimb_db")

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable pool_max_conns=50 pool_min_conns=5",
		host, port, user, password, dbname,
	)

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse config gagal: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("buat pool gagal: %w", err)
	}

	// Verifikasi koneksi
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database gagal: %w", err)
	}

	return pool, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
