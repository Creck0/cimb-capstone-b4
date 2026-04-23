#!/bin/bash
# ==========================================================
# setup_week1.sh - Script setup otomatis Week 1
# Capstone B4: CIMB Niaga Scalability
# ==========================================================

set -e

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m'

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE} CIMB Niaga Capstone - Week 1 Setup${NC}"
echo -e "${BLUE} Baseline Prototype${NC}"
echo -e "${BLUE}========================================${NC}"

# 1. Cek dependencies
echo -e "\n${YELLOW}[1/5] Memeriksa dependencies...${NC}"
command -v docker >/dev/null 2>&1 || { echo -e "${RED}Docker belum terinstall!${NC}"; exit 1; }
command -v docker-compose >/dev/null 2>&1 || command -v docker compose >/dev/null 2>&1 || { echo -e "${RED}Docker Compose belum terinstall!${NC}"; exit 1; }
echo -e "${GREEN}✓ Docker OK${NC}"

# 2. Buat folder yang diperlukan
echo -e "\n${YELLOW}[2/5] Membuat folder...${NC}"
mkdir -p results logs docker/grafana/provisioning/datasources
echo -e "${GREEN}✓ Folder siap${NC}"

# 3. Start services
echo -e "\n${YELLOW}[3/5] Menjalankan services...${NC}"
docker compose up -d --build

echo -e "${YELLOW}Menunggu PostgreSQL siap (biasanya 30-60 detik)...${NC}"
sleep 10

# Tunggu PostgreSQL ready
MAX_WAIT=60
WAIT=0
until docker exec cimb_postgres pg_isready -U cimb_user -d cimb_db >/dev/null 2>&1; do
  sleep 2
  WAIT=$((WAIT + 2))
  if [ $WAIT -ge $MAX_WAIT ]; then
    echo -e "${RED}PostgreSQL tidak ready setelah ${MAX_WAIT}s!${NC}"
    exit 1
  fi
  echo -n "."
done
echo -e "\n${GREEN}✓ PostgreSQL ready${NC}"

# 4. Seed data (ini akan memakan waktu beberapa menit)
echo -e "\n${YELLOW}[4/5] Menjalankan seed data (1 juta transaksi - ini memakan waktu ~5-10 menit)...${NC}"
echo -e "${YELLOW}Kamu bisa Ctrl+C dan lanjut ke step berikutnya, seed berjalan di background${NC}"
docker exec cimb_postgres psql -U cimb_user -d cimb_db -f /docker-entrypoint-initdb.d/002_seed.sql 2>&1 | tail -20 &
SEED_PID=$!

# 5. Verifikasi API
echo -e "\n${YELLOW}[5/5] Verifikasi API...${NC}"
sleep 5
if curl -s http://localhost:8080/health | grep -q '"status":"ok"'; then
  echo -e "${GREEN}✓ API berjalan di http://localhost:8080${NC}"
else
  echo -e "${RED}API belum ready, tunggu beberapa detik lagi${NC}"
fi

echo -e "\n${GREEN}========================================${NC}"
echo -e "${GREEN} Week 1 Setup Selesai!${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo -e "📊 Grafana Dashboard : ${BLUE}http://localhost:3000${NC} (admin/cimb2024)"
echo -e "📈 Prometheus        : ${BLUE}http://localhost:9090${NC}"
echo -e "🚀 API Endpoint      : ${BLUE}http://localhost:8080${NC}"
echo ""
echo -e "${YELLOW}Jalankan baseline test setelah seed selesai:${NC}"
echo -e "  ${BLUE}k6 run --out json=results/baseline.json scripts/k6/baseline_test.js${NC}"
echo ""
echo -e "${YELLOW}Tunggu seed data selesai:${NC}"
wait $SEED_PID
echo -e "${GREEN}✓ Seed data selesai!${NC}"

# Cek jumlah record
echo ""
echo -e "${YELLOW}Verifikasi data:${NC}"
docker exec cimb_postgres psql -U cimb_user -d cimb_db -c "
SELECT 
  'users' as tabel, COUNT(*) as jumlah FROM users
UNION ALL
SELECT 'accounts', COUNT(*) FROM accounts
UNION ALL
SELECT 'transactions', COUNT(*) FROM transactions;
"
