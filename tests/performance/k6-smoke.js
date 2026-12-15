/**
 * GEO Sentinel k6 smoke — contract health, readiness, auth session status,
 * metrics exposition, and no-store cache enforcement (zero coordinates emitted).
 *
 *   k6 run tests/performance/k6-smoke.js
 *   BASE_URL=https://localhost:8443 k6 run tests/performance/k6-smoke.js
 *   BASE_URL=http://localhost:8080 SESSION_COOKIE="geo_session=..." k6 run tests/performance/k6-smoke.js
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

const BASE = (__ENV.BASE_URL || "http://localhost:8080").replace(/\/+$/, "");
const SESSION_COOKIE = (__ENV.SESSION_COOKIE || "").trim();

function getHeader(res, name) {
  const target = name.toLowerCase();
  if (!res || !res.headers) {
    return "";
  }
  for (const key of Object.keys(res.headers)) {
    if (key.toLowerCase() === target) {
      const val = res.headers[key];
      return Array.isArray(val) ? val.join(", ") : String(val);
    }
  }
  return "";
}

function parseJSON(res) {
  try {
    return res.json();
  } catch (_) {
    return null;
  }
}

function buildJSONHeaders() {
  const headers = { Accept: "application/json" };
  if (SESSION_COOKIE) {
    headers.Cookie = SESSION_COOKIE;
  }
  return headers;
}

export default function () {
  const jsonHeaders = buildJSONHeaders();

  // 1. Liveness probe
  const health = http.get(`${BASE}/healthz`, { headers: { Accept: "application/json" } });
  const healthBody = parseJSON(health);
  check(health, {
    "healthz status 200": (r) => r.status === 200,
    "healthz json ok": () => healthBody !== null && healthBody.status === "ok",
    "healthz nosniff header": (r) => getHeader(r, "X-Content-Type-Options").toLowerCase() === "nosniff",
  });

  // 2. Readiness probe
  const ready = http.get(`${BASE}/readyz`, { headers: { Accept: "application/json" } });
  const readyBody = parseJSON(ready);
  check(ready, {
    "readyz status 200": (r) => r.status === 200,
    "readyz json ready": () => readyBody !== null && readyBody.status === "ready",
  });

  // 3. Owner/bootstrap auth state (never emits coordinates)
  const me = http.get(`${BASE}/api/v1/auth/me`, { headers: jsonHeaders });
  const meBody = parseJSON(me);
  check(me, {
    "auth/me status 200": (r) => r.status === 200,
    "auth/me json integrity": () =>
      meBody !== null &&
      typeof meBody.authenticated === "boolean" &&
      typeof meBody.setup_completed === "boolean",
    "auth/me not publicly cached": (r) => !getHeader(r, "Cache-Control").toLowerCase().includes("public"),
    "auth/me omits coordinates": (r) =>
      !r.body.includes('"latitude"') && !r.body.includes('"longitude"'),
  });

  // 4. Prometheus metrics endpoint (low-cardinality, no coordinates)
  const metrics = http.get(`${BASE}/metrics`, {
    headers: { Accept: "text/plain; version=0.0.4" },
  });
  check(metrics, {
    "metrics status 200": (r) => r.status === 200,
    "metrics exposes http counter": (r) =>
      typeof r.body === "string" && r.body.includes("geo_http_requests_total"),
    "metrics omits coordinates": (r) =>
      typeof r.body === "string" &&
      !r.body.includes("latitude=") &&
      !r.body.includes("longitude="),
  });

  // 5. Cache-Control: no-store enforcement on protected trust endpoint (never returns coordinates).
  // Unauthenticated calls legitimately return 401 with Cache-Control: no-store; authenticated calls return 200.
  const trustExpected = SESSION_COOKIE
    ? http.expectedStatuses(200)
    : http.expectedStatuses(200, 401);
  const trust = http.get(`${BASE}/api/v1/trust`, {
    headers: jsonHeaders,
    responseCallback: trustExpected,
  });
  const trustBody = parseJSON(trust);
  check(trust, {
    "trust expected status": (r) => (SESSION_COOKIE ? r.status === 200 : r.status === 401 || r.status === 200),
    "trust Cache-Control no-store": (r) =>
      getHeader(r, "Cache-Control").toLowerCase().includes("no-store"),
    "trust valid json without coordinates": (r) =>
      trustBody !== null &&
      !r.body.includes('"latitude"') &&
      !r.body.includes('"longitude"'),
  });

  sleep(1);
}
