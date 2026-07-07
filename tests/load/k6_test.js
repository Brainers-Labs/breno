// Load test for BrainersOS (H5.6). Logs in for a real token, then drives an
// authenticated read path under load with SLO thresholds enforced as pass/fail
// gates. Run against a staging deploy:
//
//   k6 run -e BASE_URL=https://staging.example.com/api/v1 \
//          -e EMAIL=loadtest@example.com -e PASSWORD=secret tests/load/k6_test.js
//
// A run that breaches any threshold exits non-zero, so this is CI-gateable.
import http from 'k6/http';
import { sleep, check } from 'k6';

const BASE = __ENV.BASE_URL || 'http://localhost:8080/api/v1';
const EMAIL = __ENV.EMAIL || 'admin@company-brain.dev';
const PASSWORD = __ENV.PASSWORD || 'changeme';

export const options = {
  stages: [
    { duration: '30s', target: 25 }, // ramp to 25 VUs
    { duration: '1m', target: 25 },  // hold
    { duration: '30s', target: 0 },  // ramp down
  ],
  thresholds: {
    // SLOs aligned with the Prometheus recording rules (H5.1).
    http_req_duration: ['p(95)<1500'],
    http_req_failed: ['rate<0.05'],
    checks: ['rate>0.95'],
  },
};

// setup() runs once; the token is shared with every VU iteration.
export function setup() {
  const res = http.post(
    `${BASE}/auth/login`,
    JSON.stringify({ email: EMAIL, password: PASSWORD }),
    { headers: { 'Content-Type': 'application/json' } }
  );
  if (res.status !== 200) {
    throw new Error(`login failed: ${res.status} ${res.body}`);
  }
  const token = res.json('data.access_token');
  if (!token) {
    throw new Error('login succeeded but no access_token in response');
  }
  return { token };
}

export default function (data) {
  const params = {
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${data.token}`,
    },
  };
  // Authenticated read: exercises JWT verify, rate limiter, and a DB query.
  const res = http.get(`${BASE}/documents?limit=20`, params);
  check(res, {
    'status is 200': (r) => r.status === 200,
  });
  sleep(1);
}
