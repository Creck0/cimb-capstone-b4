-- ==========================================================
-- MIGRATION 001: Initial Schema
-- Capstone B4 - CIMB Niaga Scalability
-- ==========================================================

-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";

-- ==========================================================
-- TABLE: users (data nasabah)
-- ==========================================================
CREATE TABLE IF NOT EXISTS users (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name        VARCHAR(255) NOT NULL,
    email       VARCHAR(255) UNIQUE NOT NULL,
    phone       VARCHAR(20),
    status      VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED', 'CLOSED')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ==========================================================
-- TABLE: accounts (rekening bank)
-- ==========================================================
CREATE TABLE IF NOT EXISTS accounts (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id),
    balance     NUMERIC(18, 2) NOT NULL DEFAULT 0.00 CHECK (balance >= 0),
    currency    VARCHAR(3) NOT NULL DEFAULT 'IDR',
    status      VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DORMANT', 'CLOSED')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ==========================================================
-- TABLE: transactions (riwayat transaksi)
-- Volume target: 1 juta transaksi/jam = ~16.667 TPS peak
-- Dataset dummy: 1-5 juta record
-- ==========================================================
CREATE TABLE IF NOT EXISTS transactions (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    source_account  UUID REFERENCES accounts(id),
    dest_account    UUID REFERENCES accounts(id),
    amount          NUMERIC(18, 2) NOT NULL CHECK (amount > 0),
    currency        VARCHAR(3) NOT NULL DEFAULT 'IDR',
    type            VARCHAR(20) NOT NULL CHECK (type IN ('TRANSFER', 'PAYMENT', 'TOPUP', 'WITHDRAWAL')),
    status          VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'COMPLETED', 'FAILED', 'REVERSED')),
    description     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ==========================================================
-- INDEXES: Baseline - minimal indexing (untuk ukur bottleneck)
-- Week 2 akan ditambah composite index yang optimal
-- ==========================================================

-- Index dasar pada accounts
CREATE INDEX IF NOT EXISTS idx_accounts_user_id ON accounts(user_id);
CREATE INDEX IF NOT EXISTS idx_accounts_status ON accounts(status);

-- Index dasar pada transactions (baseline - belum optimal)
CREATE INDEX IF NOT EXISTS idx_transactions_source ON transactions(source_account);
CREATE INDEX IF NOT EXISTS idx_transactions_dest ON transactions(dest_account);
CREATE INDEX IF NOT EXISTS idx_transactions_created_at ON transactions(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_status ON transactions(status);

-- ==========================================================
-- VIEWS: Helper untuk monitoring
-- ==========================================================
CREATE OR REPLACE VIEW v_account_summary AS
SELECT 
    a.id,
    u.name as user_name,
    a.balance,
    a.currency,
    a.status,
    COUNT(t.id) as total_transactions
FROM accounts a
JOIN users u ON a.user_id = u.id
LEFT JOIN transactions t ON t.source_account = a.id OR t.dest_account = a.id
GROUP BY a.id, u.name, a.balance, a.currency, a.status;

COMMENT ON TABLE transactions IS 'Tabel utama transaksi. Target: 1-5 juta record dummy untuk baseline test';
COMMENT ON TABLE accounts IS 'Rekening nasabah. Setiap user bisa punya multiple accounts';
