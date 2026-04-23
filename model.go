package model

import "time"

// Account merepresentasikan rekening nasabah
type Account struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Balance   float64   `json:"balance"`
	Currency  string    `json:"currency"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Transaction merepresentasikan satu transaksi keuangan
type Transaction struct {
	ID            string    `json:"id"`
	SourceAccount string    `json:"source_account"`
	DestAccount   string    `json:"dest_account"`
	Amount        float64   `json:"amount"`
	Currency      string    `json:"currency"`
	Type          string    `json:"type"` // TRANSFER, PAYMENT, TOPUP
	Status        string    `json:"status"` // PENDING, COMPLETED, FAILED
	Description   string    `json:"description"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateTransactionRequest adalah request body untuk membuat transaksi baru
type CreateTransactionRequest struct {
	SourceAccount string  `json:"source_account"`
	DestAccount   string  `json:"dest_account"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	Type          string  `json:"type"`
	Description   string  `json:"description"`
}

// BalanceResponse adalah response untuk cek saldo
type BalanceResponse struct {
	AccountID string  `json:"account_id"`
	Balance   float64 `json:"balance"`
	Currency  string  `json:"currency"`
	CacheHit  bool    `json:"cache_hit"` // selalu false di baseline
}

// ErrorResponse adalah struktur standar untuk error
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}
