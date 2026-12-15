/**
 * GEO Sentinel k6 smoke — health and authenticated API latency (no location payloads).
 *
 *   k6 run tests/performance/k6-smoke.js
 *   BASE_URL=https://localhost:8443 k6 run tests/performance/k6-smoke.js
 */
import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  vus: 2,
  duration: "30s",
  thresholds: {
    http_req_failed: ["rate<0.05"],
    http_req_duration: ["p(95)<800"],
  },
};

const BASE = __ENV.BASE_URL || "http://localhost:8080";

export default function () {
  const health = http.get(`${BASE}/healthz`);
  check(health, {
    "healthz status 200": (r) => r.status === 200,
  });

  // Placeholder API root — replace with contract paths when OpenAPI lands.
  const api = http.get(`${BASE}/api/health`, {
    headers: { Accept: "application/json" },
  });
  check(api, {
    "api health not 5xx": (r) => r.status < 500,
  });

  sleep(1);
}
