# Capstone B4 - CIMB Niaga Scalability
## Week 1: Baseline Prototype

---

## Struktur Project

```
cimb-capstone/
├── cmd/api/
│   └── main.go                   # Entry point Go API
├── internal/
│   ├── db/pool.go                # Koneksi database
│   ├── handler/handler.go        # HTTP handlers semua endpoint
│   └── model/model.go            # Struct data
├── migrations/
│   ├── 001_initial_schema.sql    # Schema tabel (users, accounts, transactions)
│   └── 002_seed_data.sql         # Generate 1 juta record dummy
├── scripts/k6/
│   └── baseline_test.js          # k6 load test script
├── docker/
│   ├── postgres.conf             # PostgreSQL tuning config
│   ├── prometheus.yml            # Prometheus scrape config
│   └── grafana/...               # Grafana provisioning
├── docker-compose.yml            # Semua services Week 1
├── Dockerfile                    # Build Go API
├── setup_week1.sh                # Script setup otomatis
└── go.mod                        # Go dependencies
```

---

## Cara Menjalankan

### Quick Start
```bash
chmod +x setup_week1.sh
./setup_week1.sh
```

### Manual
```bash
# 1. Start services
docker compose up -d --build

# 2. Tunggu seeding selesai (cek log)
docker logs cimb_postgres -f

# 3. Jalankan baseline test
k6 run --out json=results/baseline.json scripts/k6/baseline_test.js
```

---

## API Endpoints (Baseline)

| Method | Endpoint | Deskripsi |
|--------|----------|-----------|
| GET | `/health` | Health check |
| GET | `/metrics` | Prometheus metrics |
| GET | `/api/v1/accounts/{id}/balance` | Cek saldo |
| GET | `/api/v1/accounts/{id}` | Detail rekening |
| POST | `/api/v1/transactions` | Buat transaksi |
| GET | `/api/v1/transactions/{id}` | Detail transaksi |
| GET | `/api/v1/accounts/{id}/transactions` | Riwayat transaksi |

### Contoh Request
```bash
# Health check
curl http://localhost:8080/health

# Cek saldo (ganti {uuid} dengan ID dari DB)
curl http://localhost:8080/api/v1/accounts/{uuid}/balance

# Buat transaksi
curl -X POST http://localhost:8080/api/v1/transactions \
  -H "Content-Type: application/json" \
  -d '{
    "source_account": "uuid-src",
    "dest_account": "uuid-dst",
    "amount": 500000,
    "currency": "IDR",
    "type": "TRANSFER"
  }'
```

---

## Dashboard

- **Grafana**: http://localhost:3000 (admin / cimb2024)
- **Prometheus**: http://localhost:9090
- **API**: http://localhost:8080

---

## Yang Berbeda di Tiap Week

| Komponen | Week 1 | Week 2 | Week 3 | Week 4 |
|----------|--------|--------|--------|--------|
| Redis Cache | ❌ | ✅ | ✅ | ✅ |
| PgBouncer | ❌ | ✅ | ✅ | ✅ |
| Read Replica | ❌ | ✅ | ✅ | ✅ |
| RabbitMQ | ❌ | ❌ | ✅ | ✅ |
| Rate Limiter | ❌ | ❌ | ✅ | ✅ |
| Circuit Breaker | ❌ | ❌ | ✅ | ✅ |
| Grafana SLO | Basic | Basic | SLO | Full SLO |

---

## Output yang Diharapkan dari Baseline Test

Setelah load test berjalan, file `results/baseline_result_*.json` akan berisi:
- **p50/p95/p99** latency per endpoint
- **TPS aktual** yang tercapai
- **Error rate** saat spike
- **Titik bottleneck** (biasanya di 100-200 concurrent users)

Data ini menjadi **acuan perbandingan** di Week 5 setelah semua optimasi diterapkan.
