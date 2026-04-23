-- ==========================================================
-- SEED DATA: Generate 1-5 Juta Record Dummy
-- Capstone B4 - CIMB Niaga Scalability - Week 1
--
-- Cara pakai:
--   psql -U cimb_user -d cimb_db -f 002_seed_data.sql
--
-- Estimasi waktu: ~5-15 menit untuk 1 juta transaksi
-- ==========================================================

-- Nonaktifkan autocommit untuk performa insert batch
BEGIN;

-- ==========================================================
-- 1. Generate Users (10.000 nasabah dummy)
-- ==========================================================
INSERT INTO users (id, name, email, phone, status, created_at)
SELECT
    uuid_generate_v4(),
    'Nasabah ' || gs::TEXT,
    'nasabah' || gs::TEXT || '@cimb-dummy.co.id',
    '08' || LPAD((gs % 9000000000 + 1000000000)::TEXT, 10, '0'),
    CASE WHEN gs % 50 = 0 THEN 'SUSPENDED' ELSE 'ACTIVE' END,
    NOW() - (RANDOM() * INTERVAL '3 years')
FROM generate_series(1, 10000) gs
ON CONFLICT DO NOTHING;

-- ==========================================================
-- 2. Generate Accounts (1-3 rekening per user = ~20.000 akun)
-- ==========================================================
INSERT INTO accounts (id, user_id, balance, currency, status, created_at)
SELECT
    uuid_generate_v4(),
    u.id,
    ROUND((RANDOM() * 100000000 + 100000)::NUMERIC, 2),  -- Saldo Rp 100rb - Rp 100jt
    'IDR',
    CASE WHEN u.status = 'SUSPENDED' THEN 'DORMANT' ELSE 'ACTIVE' END,
    u.created_at + (RANDOM() * INTERVAL '30 days')
FROM users u
CROSS JOIN generate_series(1, 2) gs  -- 2 akun per user = 20.000 akun total
ON CONFLICT DO NOTHING;

COMMIT;

-- ==========================================================
-- 3. Generate Transactions (1 JUTA record)
-- Dibagi dalam batch 100rb untuk menghindari lock lama
-- ==========================================================

-- Batch 1: 100.000 transaksi (Jan - Mar 2024)
DO $$
DECLARE
    batch_size INT := 100000;
    total_target INT := 1000000;  -- 1 juta transaksi
    inserted INT := 0;
    src_id UUID;
    dst_id UUID;
BEGIN
    RAISE NOTICE 'Mulai generate % transaksi dummy...', total_target;
    
    WHILE inserted < total_target LOOP
        INSERT INTO transactions (
            id, source_account, dest_account, amount, 
            currency, type, status, description, created_at, updated_at
        )
        SELECT
            uuid_generate_v4(),
            a1.id AS source_account,
            a2.id AS dest_account,
            ROUND((RANDOM() * 10000000 + 10000)::NUMERIC, 2),  -- Rp 10rb - Rp 10jt
            'IDR',
            (ARRAY['TRANSFER', 'PAYMENT', 'TOPUP', 'WITHDRAWAL'])[1 + FLOOR(RANDOM() * 4)::INT],
            (ARRAY['COMPLETED', 'COMPLETED', 'COMPLETED', 'FAILED', 'REVERSED'])[1 + FLOOR(RANDOM() * 5)::INT],
            'Transaksi dummy ' || gs::TEXT,
            -- Distribusi waktu: peak saat lebaran (Maret-April) dan akhir tahun
            CASE 
                WHEN gs % 10 < 3 THEN 
                    -- 30% transaksi di bulan lebaran/peak season
                    TIMESTAMP '2024-03-20' + (RANDOM() * INTERVAL '20 days')
                WHEN gs % 10 < 5 THEN
                    -- 20% transaksi akhir tahun
                    TIMESTAMP '2024-12-20' + (RANDOM() * INTERVAL '15 days')
                ELSE
                    -- 50% transaksi tersebar sepanjang tahun
                    TIMESTAMP '2024-01-01' + (RANDOM() * INTERVAL '365 days')
            END,
            NOW()
        FROM 
            (SELECT id FROM accounts WHERE status = 'ACTIVE' ORDER BY RANDOM() LIMIT batch_size) a1
        JOIN 
            (SELECT id FROM accounts WHERE status = 'ACTIVE' ORDER BY RANDOM() LIMIT batch_size) a2
            ON a1.id != a2.id
        FROM generate_series(1, batch_size) gs
        LIMIT batch_size;
        
        inserted := inserted + batch_size;
        RAISE NOTICE 'Progress: % / % transaksi selesai (%.1f%%)', 
            inserted, total_target, (inserted::FLOAT / total_target * 100);
        
        PERFORM pg_sleep(0.1);  -- Jeda kecil antar batch
    END LOOP;
    
    RAISE NOTICE 'Selesai! Total % transaksi berhasil di-generate', inserted;
END $$;

-- ==========================================================
-- 4. Verifikasi hasil seed
-- ==========================================================
DO $$
DECLARE
    user_count INT;
    account_count INT;
    trx_count INT;
    total_volume NUMERIC;
BEGIN
    SELECT COUNT(*) INTO user_count FROM users;
    SELECT COUNT(*) INTO account_count FROM accounts;
    SELECT COUNT(*) INTO trx_count FROM transactions;
    SELECT COALESCE(SUM(amount), 0) INTO total_volume FROM transactions WHERE status = 'COMPLETED';
    
    RAISE NOTICE '=== HASIL SEED DATA ===';
    RAISE NOTICE 'Users     : %', user_count;
    RAISE NOTICE 'Accounts  : %', account_count;
    RAISE NOTICE 'Transactions: %', trx_count;
    RAISE NOTICE 'Total Volume: Rp %', TO_CHAR(total_volume, 'FM999,999,999,999');
    RAISE NOTICE '=======================';
END $$;
