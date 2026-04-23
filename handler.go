package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/capstone/cimb-niaga/internal/model"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Prometheus metrics
var (
	requestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Durasi HTTP request dalam detik",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1.0, 2.0, 5.0, 10.0},
	}, []string{"method", "endpoint", "status"})

	requestTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total HTTP requests",
	}, []string{"method", "endpoint", "status"})

	dbQueryDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "db_query_duration_seconds",
		Help:    "Durasi query database dalam detik",
		Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1.0},
	}, []string{"query_type"})
)

// Handler menyimpan dependency
type Handler struct {
	pool *pgxpool.Pool
}

// NewHandler membuat instance handler baru
func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

// ==================== ACCOUNT HANDLERS ====================

// GetBalance mengambil saldo rekening langsung dari DB (baseline - tanpa cache)
func (h *Handler) GetBalance(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	accountID := chi.URLParam(r, "id")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// BASELINE: langsung query ke database primary
	dbStart := time.Now()
	var balance model.BalanceResponse
	err := h.pool.QueryRow(ctx,
		"SELECT id, balance, currency FROM accounts WHERE id = $1 AND status = 'ACTIVE'",
		accountID,
	).Scan(&balance.AccountID, &balance.Balance, &balance.Currency)
	dbQueryDuration.WithLabelValues("select_balance").Observe(time.Since(dbStart).Seconds())

	if err != nil {
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Rekening tidak ditemukan")
		recordMetrics("GET", "/api/v1/accounts/{id}/balance", "404", start)
		return
	}

	balance.CacheHit = false // baseline selalu false

	writeJSON(w, http.StatusOK, balance)
	recordMetrics("GET", "/api/v1/accounts/{id}/balance", "200", start)
}

// GetAccount mengambil detail rekening
func (h *Handler) GetAccount(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	accountID := chi.URLParam(r, "id")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	dbStart := time.Now()
	var acc model.Account
	err := h.pool.QueryRow(ctx,
		`SELECT id, user_id, balance, currency, status, created_at, updated_at 
		 FROM accounts WHERE id = $1`,
		accountID,
	).Scan(&acc.ID, &acc.UserID, &acc.Balance, &acc.Currency, &acc.Status, &acc.CreatedAt, &acc.UpdatedAt)
	dbQueryDuration.WithLabelValues("select_account").Observe(time.Since(dbStart).Seconds())

	if err != nil {
		writeError(w, http.StatusNotFound, "ACCOUNT_NOT_FOUND", "Rekening tidak ditemukan")
		recordMetrics("GET", "/api/v1/accounts/{id}", "404", start)
		return
	}

	writeJSON(w, http.StatusOK, acc)
	recordMetrics("GET", "/api/v1/accounts/{id}", "200", start)
}

// ==================== TRANSACTION HANDLERS ====================

// CreateTransaction membuat transaksi baru secara SINKRON (baseline)
// Di week selanjutnya ini akan diganti dengan async queue
func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req model.CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Format request tidak valid")
		recordMetrics("POST", "/api/v1/transactions", "400", start)
		return
	}

	// Validasi dasar
	if req.SourceAccount == "" || req.DestAccount == "" || req.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "source_account, dest_account, dan amount wajib diisi")
		recordMetrics("POST", "/api/v1/transactions", "400", start)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// BASELINE: eksekusi langsung ke DB dalam satu transaksi SQL
	dbStart := time.Now()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal memulai transaksi database")
		recordMetrics("POST", "/api/v1/transactions", "500", start)
		return
	}
	defer tx.Rollback(ctx)

	// Cek saldo sumber cukup
	var srcBalance float64
	err = tx.QueryRow(ctx,
		"SELECT balance FROM accounts WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE",
		req.SourceAccount,
	).Scan(&srcBalance)
	if err != nil {
		writeError(w, http.StatusNotFound, "SOURCE_NOT_FOUND", "Rekening sumber tidak ditemukan")
		recordMetrics("POST", "/api/v1/transactions", "404", start)
		return
	}

	if srcBalance < req.Amount {
		writeError(w, http.StatusUnprocessableEntity, "INSUFFICIENT_BALANCE", "Saldo tidak mencukupi")
		recordMetrics("POST", "/api/v1/transactions", "422", start)
		return
	}

	// Debit sumber
	_, err = tx.Exec(ctx,
		"UPDATE accounts SET balance = balance - $1, updated_at = NOW() WHERE id = $2",
		req.Amount, req.SourceAccount,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DEBIT_ERROR", "Gagal debit rekening sumber")
		recordMetrics("POST", "/api/v1/transactions", "500", start)
		return
	}

	// Kredit tujuan
	_, err = tx.Exec(ctx,
		"UPDATE accounts SET balance = balance + $1, updated_at = NOW() WHERE id = $2",
		req.Amount, req.DestAccount,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREDIT_ERROR", "Gagal kredit rekening tujuan")
		recordMetrics("POST", "/api/v1/transactions", "500", start)
		return
	}

	// Catat transaksi
	currency := req.Currency
	if currency == "" {
		currency = "IDR"
	}
	txType := req.Type
	if txType == "" {
		txType = "TRANSFER"
	}

	var trxID string
	err = tx.QueryRow(ctx,
		`INSERT INTO transactions (source_account, dest_account, amount, currency, type, status, description, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, 'COMPLETED', $6, NOW(), NOW())
		 RETURNING id`,
		req.SourceAccount, req.DestAccount, req.Amount, currency, txType, req.Description,
	).Scan(&trxID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INSERT_ERROR", "Gagal menyimpan transaksi")
		recordMetrics("POST", "/api/v1/transactions", "500", start)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "COMMIT_ERROR", "Gagal commit transaksi")
		recordMetrics("POST", "/api/v1/transactions", "500", start)
		return
	}
	dbQueryDuration.WithLabelValues("create_transaction").Observe(time.Since(dbStart).Seconds())

	resp := map[string]interface{}{
		"transaction_id": trxID,
		"status":         "COMPLETED",
		"amount":         req.Amount,
		"message":        "Transaksi berhasil diproses (mode: baseline sinkron)",
	}
	writeJSON(w, http.StatusCreated, resp)
	recordMetrics("POST", "/api/v1/transactions", "201", start)
}

// GetTransaction mengambil detail satu transaksi
func (h *Handler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	txID := chi.URLParam(r, "id")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	dbStart := time.Now()
	var trx model.Transaction
	err := h.pool.QueryRow(ctx,
		`SELECT id, source_account, dest_account, amount, currency, type, status, description, created_at, updated_at
		 FROM transactions WHERE id = $1`,
		txID,
	).Scan(&trx.ID, &trx.SourceAccount, &trx.DestAccount, &trx.Amount,
		&trx.Currency, &trx.Type, &trx.Status, &trx.Description,
		&trx.CreatedAt, &trx.UpdatedAt)
	dbQueryDuration.WithLabelValues("select_transaction").Observe(time.Since(dbStart).Seconds())

	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Transaksi tidak ditemukan")
		recordMetrics("GET", "/api/v1/transactions/{id}", "404", start)
		return
	}

	writeJSON(w, http.StatusOK, trx)
	recordMetrics("GET", "/api/v1/transactions/{id}", "200", start)
}

// GetAccountTransactions mengambil riwayat transaksi akun dengan pagination
func (h *Handler) GetAccountTransactions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	accountID := chi.URLParam(r, "id")

	// Pagination params
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")
	limit, _ := strconv.Atoi(limitStr)
	offset, _ := strconv.Atoi(offsetStr)
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	dbStart := time.Now()
	rows, err := h.pool.Query(ctx,
		`SELECT id, source_account, dest_account, amount, currency, type, status, description, created_at, updated_at
		 FROM transactions 
		 WHERE source_account = $1 OR dest_account = $1
		 ORDER BY created_at DESC
		 LIMIT $2 OFFSET $3`,
		accountID, limit, offset,
	)
	dbQueryDuration.WithLabelValues("select_account_transactions").Observe(time.Since(dbStart).Seconds())

	if err != nil {
		writeError(w, http.StatusInternalServerError, "DB_ERROR", "Gagal mengambil data transaksi")
		recordMetrics("GET", "/api/v1/accounts/{id}/transactions", "500", start)
		return
	}
	defer rows.Close()

	transactions := []model.Transaction{}
	for rows.Next() {
		var trx model.Transaction
		if err := rows.Scan(&trx.ID, &trx.SourceAccount, &trx.DestAccount, &trx.Amount,
			&trx.Currency, &trx.Type, &trx.Status, &trx.Description,
			&trx.CreatedAt, &trx.UpdatedAt); err != nil {
			continue
		}
		transactions = append(transactions, trx)
	}

	resp := map[string]interface{}{
		"account_id":   accountID,
		"transactions": transactions,
		"limit":        limit,
		"offset":       offset,
	}
	writeJSON(w, http.StatusOK, resp)
	recordMetrics("GET", "/api/v1/accounts/{id}/transactions", "200", start)
}

// ==================== HELPER FUNCTIONS ====================

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, errCode, message string) {
	writeJSON(w, status, model.ErrorResponse{
		Error:   errCode,
		Message: message,
		Code:    status,
	})
}

func recordMetrics(method, endpoint, status string, start time.Time) {
	duration := time.Since(start).Seconds()
	requestDuration.WithLabelValues(method, endpoint, status).Observe(duration)
	requestTotal.WithLabelValues(method, endpoint, status).Inc()
	fmt.Printf("[%s] %s %s -> %s (%.3fms)\n",
		time.Now().Format("15:04:05"), method, endpoint, status, duration*1000)
}
