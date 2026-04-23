/**
 * k6 Load Test - BASELINE Week 1
 * Capstone B4: CIMB Niaga Scalability
 *
 * Cara jalankan:
 *   k6 run scripts/k6/baseline_test.js
 *   k6 run --out json=results/baseline_result.json scripts/k6/baseline_test.js
 *
 * Target baseline (sebelum optimasi):
 *   - Ukur throughput aktual (TPS)
 *   - Catat latensi p50/p95/p99
 *   - Catat error rate
 *   - Catat titik di mana sistem mulai tidak stabil
 */

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';
import { randomItem, randomIntBetween } from 'https://jslib.k6.io/k6-utils/1.4.0/index.js';

// ============================================================
// Custom Metrics untuk monitoring lebih detail
// ============================================================
const errorRate = new Rate('error_rate');
const balanceLatency = new Trend('balance_latency_ms', true);
const createTrxLatency = new Trend('create_trx_latency_ms', true);
const getTrxLatency = new Trend('get_trx_latency_ms', true);
const successfulTransactions = new Counter('successful_transactions');
const failedTransactions = new Counter('failed_transactions');

// ============================================================
// Konfigurasi Test
// ============================================================
const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

// Account IDs dummy untuk testing (akan diganti dengan data real dari DB)
// Jalankan: SELECT id FROM accounts LIMIT 100; dan paste hasilnya
const ACCOUNT_IDS = [
  // Akan di-populate dari DB saat test berjalan
  // Untuk sementara gunakan format UUID dummy
  __ENV.ACCOUNT_ID_1 || 'acc-dummy-001',
  __ENV.ACCOUNT_ID_2 || 'acc-dummy-002',
  __ENV.ACCOUNT_ID_3 || 'acc-dummy-003',
];

// ============================================================
// Skenario Load Test
// ============================================================
export const options = {
  scenarios: {
    // Skenario 1: Ramp-up bertahap (warm-up)
    ramp_up: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '1m', target: 50 },   // Ramp up ke 50 VU
        { duration: '2m', target: 50 },   // Sustain 50 VU
        { duration: '30s', target: 0 },   // Ramp down
      ],
      gracefulRampDown: '30s',
      tags: { scenario: 'ramp_up' },
      exec: 'baselineTest',
    },

    // Skenario 2: Sustained load (beban stabil)
    sustained_load: {
      executor: 'constant-vus',
      vus: 100,
      duration: '3m',
      startTime: '4m',  // Mulai setelah ramp_up selesai
      tags: { scenario: 'sustained' },
      exec: 'baselineTest',
    },

    // Skenario 3: Spike test (lonjakan tiba-tiba seperti peak lebaran)
    spike_test: {
      executor: 'ramping-vus',
      startVUs: 10,
      stages: [
        { duration: '30s', target: 10 },   // Baseline rendah
        { duration: '30s', target: 300 },  // SPIKE: naik ke 300 VU tiba-tiba
        { duration: '1m', target: 300 },   // Pertahankan spike
        { duration: '30s', target: 10 },   // Turun kembali
      ],
      startTime: '8m',  // Mulai setelah sustained_load
      tags: { scenario: 'spike' },
      exec: 'baselineTest',
    },
  },

  // Thresholds - target SLO (ini baseline, diperkirakan AKAN GAGAL)
  thresholds: {
    // p95 latency < 2 detik (target SLO)
    'http_req_duration{scenario:ramp_up}': ['p(95)<2000'],
    'http_req_duration{scenario:sustained}': ['p(95)<2000'],
    
    // Error rate < 1% (target SLO)
    'error_rate': ['rate<0.01'],
    
    // Baseline metrics (untuk dokumentasi, bukan hard fail)
    'balance_latency_ms': ['p(50)<500', 'p(95)<2000'],
    'create_trx_latency_ms': ['p(50)<1000', 'p(95)<5000'],
  },

  // Output summary
  summaryTrendStats: ['min', 'avg', 'med', 'p(75)', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

// ============================================================
// Test Functions
// ============================================================

/**
 * Fungsi utama: mix workload realistis
 * Distribusi: 70% read (balance/inquiry), 30% write (create transaction)
 */
export function baselineTest() {
  const rand = Math.random();

  if (rand < 0.40) {
    // 40%: Cek saldo (paling sering dilakukan)
    checkBalance();
  } else if (rand < 0.70) {
    // 30%: Lihat riwayat transaksi
    getTransactionHistory();
  } else if (rand < 0.85) {
    // 15%: Lihat detail transaksi spesifik
    getTransactionDetail();
  } else {
    // 15%: Buat transaksi baru (write operation)
    createTransaction();
  }

  // Think time realistis antar request (0.5-2 detik)
  sleep(Math.random() * 1.5 + 0.5);
}

/**
 * GET /api/v1/accounts/{id}/balance
 */
function checkBalance() {
  const accountId = randomItem(ACCOUNT_IDS);
  const start = Date.now();

  const res = http.get(`${BASE_URL}/api/v1/accounts/${accountId}/balance`, {
    tags: { endpoint: 'get_balance', type: 'read' },
    timeout: '10s',
  });

  const duration = Date.now() - start;
  balanceLatency.add(duration);

  const success = check(res, {
    'balance: status 200': (r) => r.status === 200,
    'balance: has balance field': (r) => {
      try {
        return JSON.parse(r.body).balance !== undefined;
      } catch { return false; }
    },
    'balance: latency < 2s': () => duration < 2000,
  });

  errorRate.add(!success);
  if (!success && res.status !== 404) {
    failedTransactions.add(1);
    console.log(`[GAGAL] GET balance ${accountId}: status=${res.status}, duration=${duration}ms`);
  }
}

/**
 * GET /api/v1/accounts/{id}/transactions
 */
function getTransactionHistory() {
  const accountId = randomItem(ACCOUNT_IDS);
  const limit = randomIntBetween(5, 20);
  const start = Date.now();

  const res = http.get(
    `${BASE_URL}/api/v1/accounts/${accountId}/transactions?limit=${limit}&offset=0`,
    {
      tags: { endpoint: 'get_history', type: 'read' },
      timeout: '15s',
    }
  );

  const duration = Date.now() - start;
  getTrxLatency.add(duration);

  const success = check(res, {
    'history: status 200': (r) => r.status === 200,
    'history: has transactions array': (r) => {
      try {
        const body = JSON.parse(r.body);
        return Array.isArray(body.transactions);
      } catch { return false; }
    },
    'history: latency < 3s': () => duration < 3000,
  });

  errorRate.add(!success);
}

/**
 * GET /api/v1/transactions/{id}
 */
function getTransactionDetail() {
  // Gunakan random UUID untuk simulasi lookup
  const fakeId = generateUUID();
  const start = Date.now();

  const res = http.get(`${BASE_URL}/api/v1/transactions/${fakeId}`, {
    tags: { endpoint: 'get_transaction', type: 'read' },
    timeout: '10s',
  });

  const duration = Date.now() - start;
  getTrxLatency.add(duration);

  // 404 diterima karena ID random, hanya cek tidak ada 500
  const success = check(res, {
    'trx_detail: no server error': (r) => r.status !== 500 && r.status !== 503,
    'trx_detail: latency < 2s': () => duration < 2000,
  });

  errorRate.add(!success);
}

/**
 * POST /api/v1/transactions
 */
function createTransaction() {
  const srcId = randomItem(ACCOUNT_IDS);
  const dstId = randomItem(ACCOUNT_IDS.filter(id => id !== srcId));
  const amount = randomIntBetween(10000, 5000000);
  const start = Date.now();

  const payload = JSON.stringify({
    source_account: srcId,
    dest_account: dstId,
    amount: amount,
    currency: 'IDR',
    type: 'TRANSFER',
    description: `Transfer k6 test ${Date.now()}`,
  });

  const res = http.post(`${BASE_URL}/api/v1/transactions`, payload, {
    headers: { 'Content-Type': 'application/json' },
    tags: { endpoint: 'create_transaction', type: 'write' },
    timeout: '15s',
  });

  const duration = Date.now() - start;
  createTrxLatency.add(duration);

  const success = check(res, {
    'create_trx: status 2xx': (r) => r.status >= 200 && r.status < 300,
    'create_trx: has transaction_id': (r) => {
      try {
        return JSON.parse(r.body).transaction_id !== undefined;
      } catch { return false; }
    },
    'create_trx: latency < 5s': () => duration < 5000,
  });

  errorRate.add(!success);
  if (success) {
    successfulTransactions.add(1);
  } else {
    failedTransactions.add(1);
    console.log(`[GAGAL] POST transaction: status=${res.status}, duration=${duration}ms`);
  }
}

// ============================================================
// Setup & Teardown
// ============================================================

export function setup() {
  console.log('=== CIMB Niaga Baseline Load Test - Week 1 ===');
  console.log(`Target URL: ${BASE_URL}`);
  console.log('Mode: BASELINE (tanpa cache, tanpa queue)');
  console.log('Distribusi: 40% balance check, 30% history, 15% trx detail, 15% create trx');
  console.log('================================================');

  // Verifikasi server aktif
  const res = http.get(`${BASE_URL}/health`);
  if (res.status !== 200) {
    throw new Error(`Server tidak aktif di ${BASE_URL}. Status: ${res.status}`);
  }
  console.log('Server aktif. Mulai test...');

  return { startTime: Date.now() };
}

export function handleSummary(data) {
  const timestamp = new Date().toISOString().replace(/[:.]/g, '-');
  
  return {
    // Simpan hasil JSON untuk analisis
    [`results/baseline_result_${timestamp}.json`]: JSON.stringify(data, null, 2),
    
    // Print ke stdout
    stdout: generateTextReport(data),
  };
}

function generateTextReport(data) {
  const metrics = data.metrics;
  const report = `
╔════════════════════════════════════════════════════════════╗
║         LAPORAN BASELINE LOAD TEST - WEEK 1               ║
║         Capstone B4: CIMB Niaga Scalability               ║
╠════════════════════════════════════════════════════════════╣
║ METRIK HTTP REQUEST (Semua Endpoint)                       ║
╠════════════════════════════════════════════════════════════╣
║ p50 (median) : ${formatMs(metrics.http_req_duration?.values?.['p(50)'])}ms
║ p75          : ${formatMs(metrics.http_req_duration?.values?.['p(75)'])}ms
║ p90          : ${formatMs(metrics.http_req_duration?.values?.['p(90)'])}ms
║ p95          : ${formatMs(metrics.http_req_duration?.values?.['p(95)'])}ms
║ p99          : ${formatMs(metrics.http_req_duration?.values?.['p(99)'])}ms
║ Max          : ${formatMs(metrics.http_req_duration?.values?.max)}ms
╠════════════════════════════════════════════════════════════╣
║ THROUGHPUT & ERROR                                         ║
╠════════════════════════════════════════════════════════════╣
║ Total Requests   : ${metrics.http_reqs?.values?.count || 'N/A'}
║ Request Rate     : ${formatFloat(metrics.http_reqs?.values?.rate)} req/s
║ Error Rate       : ${formatPct(metrics.error_rate?.values?.rate)}%
║ Trx Sukses       : ${metrics.successful_transactions?.values?.count || 0}
║ Trx Gagal        : ${metrics.failed_transactions?.values?.count || 0}
╠════════════════════════════════════════════════════════════╣
║ PER-ENDPOINT LATENCY                                       ║
╠════════════════════════════════════════════════════════════╣
║ Balance Check p95: ${formatMs(metrics.balance_latency_ms?.values?.['p(95)'])}ms
║ Create Trx p95   : ${formatMs(metrics.create_trx_latency_ms?.values?.['p(95)'])}ms
║ Get Trx p95      : ${formatMs(metrics.get_trx_latency_ms?.values?.['p(95)'])}ms
╠════════════════════════════════════════════════════════════╣
║ THRESHOLD RESULTS                                          ║
╠════════════════════════════════════════════════════════════╣
║ (Lihat bagian thresholds di output k6 di atas)            ║
╚════════════════════════════════════════════════════════════╝

CATATAN BASELINE:
- Hasil ini adalah KONDISI SEBELUM OPTIMASI
- Diperkirakan p95 > 2 detik saat spike test (sistem belum scalable)
- Data ini menjadi acuan perbandingan di Week 5
- Simpan file JSON untuk dokumentasi laporan
`;
  return report;
}

// ============================================================
// Helper Functions
// ============================================================
function generateUUID() {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
    const r = Math.random() * 16 | 0;
    const v = c === 'x' ? r : (r & 0x3 | 0x8);
    return v.toString(16);
  });
}

function formatMs(val) {
  if (val === undefined || val === null) return 'N/A';
  return val.toFixed(2).padStart(8);
}

function formatFloat(val) {
  if (val === undefined || val === null) return 'N/A';
  return val.toFixed(2);
}

function formatPct(val) {
  if (val === undefined || val === null) return 'N/A';
  return (val * 100).toFixed(2);
}
