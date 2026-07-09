// Load test for BrainersOS (H5.6). Drives an authenticated read path under
// concurrent multi-tenant load with SLO thresholds enforced as pass/fail
// gates. Each VU acts as its own tenant (distinct registered user + org) so
// the test measures real per-tenant capacity rather than tripping the
// per-endpoint rate limiter (20 req/min/user/endpoint, DEC-004) with one
// shared identity. Run against a staging deploy:
//
//   k6 run -e BASE_URL=https://staging.example.com/api/v1 tests/load/k6_test.js
//
// Against an existing shared account instead of per-VU registration:
//   k6 run -e BASE_URL=... -e EMAIL=you@example.com -e PASSWORD=secret \
//          -e SHARED=1 tests/load/k6_test.js
//
// A run that breaches any threshold exits non-zero, so this is CI-gateable.
import http from 'k6/http';
import { sleep, check } from 'k6';
import exec from 'k6/execution';

const BASE = __ENV.BASE_URL || 'http://localhost:8080/api/v1';
const SHARED = __ENV.SHARED === '1';
const EMAIL = __ENV.EMAIL || 'admin@company-brain.dev';
const PASSWORD = __ENV.PASSWORD || 'changeme';
const VUS = Number(__ENV.VUS || 25);

export const options = {
  stages: [
    { duration: '30s', target: VUS }, // ramp
    { duration: '1m', target: VUS },  // hold
    { duration: '30s', target: 0 },   // ramp down
  ],
  thresholds: {
    // SLOs aligned with the Prometheus recording rules (H5.1).
    http_req_duration: ['p(95)<1500'],
    http_req_failed: ['rate<0.05'],
    checks: ['rate>0.95'],
  },
};

const jsonHeaders = { 'Content-Type': 'application/json' };

function login(email, password) {
  const res = http.post(`${BASE}/auth/login`, JSON.stringify({ email, password }), { headers: jsonHeaders });
  if (res.status !== 200) throw new Error(`login failed: ${res.status} ${res.body}`);
  const token = res.json('data.access_token');
  if (!token) throw new Error('login ok but no access_token');
  return token;
}

// setup() provisions one identity per VU. SHARED mode reuses a single account
// (useful when the deploy forbids self-registration) at the cost of exercising
// the per-user rate limiter instead of aggregate capacity.
export function setup() {
  if (SHARED) {
    return { shared: login(EMAIL, PASSWORD) };
  }
  const stamp = Date.now();
  const tokens = [];
  for (let i = 1; i <= VUS; i++) {
    const email = `loadtest+${stamp}-${i}@brainers.dev`;
    const reg = http.post(
      `${BASE}/auth/register`,
      JSON.stringify({ email, password: 'L0ad!Test2026', name: `Load ${i}`, organization_name: `Load Org ${i}` }),
      { headers: jsonHeaders }
    );
    // 201 created or 409 already-taken (re-run) → log in to get a fresh token.
    tokens.push(reg.status === 201 && reg.json('data.access_token')
      ? reg.json('data.access_token')
      : login(email, 'L0ad!Test2026'));
  }
  return { tokens };
}

export default function (data) {
  const token = SHARED ? data.shared : data.tokens[(exec.vu.idInTest - 1) % data.tokens.length];
  const params = { headers: { ...jsonHeaders, Authorization: `Bearer ${token}` } };

  // Authenticated read: exercises JWT verify, rate limiter, and a DB query.
  const res = http.get(`${BASE}/documents?limit=20`, params);
  check(res, { 'status is 200': (r) => r.status === 200 });

  // Pace within the 20 req/min/user/endpoint budget (~1 per 3s) so the test
  // measures latency under concurrency, not the limiter. SHARED mode keeps
  // 1s to deliberately exercise the limiter.
  sleep(SHARED ? 1 : 3);
}
