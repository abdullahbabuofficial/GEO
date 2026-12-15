/**
 * GEO Sentinel UX / a11y evidence capture.
 *
 * Does not change application code. Drives the local Vite apps with Playwright,
 * writes screenshots + axe summaries + probe JSON under
 * docs/pipeline/ux-audit-2026-12-15/.
 *
 * Usage (apps already on :5173 / :5174 / :5175):
 *   node scripts/ux-audit.mjs
 */
import { createRequire } from 'node:module';
import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import AxeBuilder from '../tests/e2e/node_modules/@axe-core/playwright/dist/index.mjs';

const require = createRequire(new URL('../tests/e2e/package.json', import.meta.url));
const { chromium } = require('@playwright/test');

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const OUT = path.join(ROOT, 'docs/pipeline/ux-audit-2026-12-15');
const SHOTS = path.join(OUT, 'screenshots');

const PUBLIC = process.env.GEO_PUBLIC_URL ?? 'http://127.0.0.1:5173';
const USER = process.env.GEO_USER_URL ?? 'http://127.0.0.1:5174';
const ADMIN = process.env.GEO_ADMIN_URL ?? 'http://127.0.0.1:5175';

const WIDTHS = [360, 768, 1280, 1920];
const NOW = '2026-12-15T07:00:00.000Z';

const publicRoutes = [
  ['home', '/'],
  ['setup', '/setup'],
  ['login', '/login'],
  ['recovery', '/recovery'],
  ['auth-callback', '/auth/callback'],
  ['offline', '/offline'],
  ['unknown', '/no-such-page'],
];

const publicStates = [
  ['home-loading', '/?state=loading'],
  ['home-empty', '/?state=empty'],
  ['home-error', '/?state=error'],
  ['home-partial', '/?state=partial'],
  ['home-demo', '/?demo=1'],
  ['setup-error-state', '/setup?state=error'],
  ['login-demo', '/login?demo=1'],
];

const userRoutes = [
  ['home', '/app'],
  ['map', '/app/map'],
  ['devices', '/app/devices'],
  ['device-detail', '/app/devices/dev_alpha'],
  ['enroll', '/app/enroll'],
  ['places', '/app/places'],
  ['place-new', '/app/places/new'],
  ['place-detail', '/app/places/place_home'],
  ['alerts', '/app/alerts'],
  ['trust', '/app/trust'],
  ['trips', '/app/trips'],
  ['trip-detail', '/app/trips/trip_sample'],
  ['notifications', '/app/notifications'],
  ['more', '/app/more'],
  ['settings', '/app/settings'],
  ['privacy', '/app/privacy'],
  ['security', '/app/security'],
  ['offline', '/app/offline'],
  ['unknown', '/app/no-such-page'],
];

const userStates = [
  ['devices-loading', '/app/devices?state=loading'],
  ['devices-empty', '/app/devices?state=empty'],
  ['devices-error', '/app/devices?state=error'],
  ['devices-partial', '/app/devices?state=partial'],
  ['devices-demo', '/app/devices?demo=1'],
  ['map-empty-forced', '/app/map?state=empty'],
  ['map-error-forced', '/app/map?state=error'],
];

const adminRoutes = [
  ['step-up', '/admin/step-up'],
  ['overview', '/admin'],
  ['health', '/admin/health'],
  ['carriers', '/admin/carriers'],
  ['subscriptions', '/admin/subscriptions'],
  ['events', '/admin/events'],
  ['metrics', '/admin/metrics'],
  ['audit', '/admin/audit'],
  ['backups', '/admin/backups'],
  ['config', '/admin/config'],
  ['unknown-devices', '/admin/devices'],
  ['unknown-sessions', '/admin/sessions'],
  ['unknown-system', '/admin/system'],
];

const records = [];
const probes = [];

function heightFor(width) {
  if (width <= 360) return 800;
  if (width <= 768) return 1024;
  return 900;
}

function slug(parts) {
  return parts
    .join('__')
    .replace(/[^a-z0-9_-]+/gi, '-')
    .replace(/-+/g, '-')
    .toLowerCase();
}

const ME = {
  owner_id: 'owner_audit_fixture',
  display_name: 'Audit Owner',
  setup_completed: true,
  step_up_active: false,
  theme_preference: 'dark',
  session_id: 'sess_audit_fixture',
  authenticated: true,
  settings: { alert_email: '', quiet_hours: false },
};

const DEVICE = {
  id: 'dev_alpha',
  owner_id: ME.owner_id,
  label: 'Field Unit Alpha',
  platform: 'android',
  status: 'active',
  last_seen_at: NOW,
  created_at: NOW,
  trust: {
    device_id: 'dev_alpha',
    assessed_at: NOW,
    aggregate_score: 0.91,
    confidence: 'high',
    signals: [
      {
        source: 'device_gnss',
        mode: 'none',
        label: 'Device',
        score: 0.91,
        summary: 'Fixture GNSS evidence for the UX audit',
        observed_at: NOW,
      },
    ],
    caveats: ['Audit fixture — not a live provider'],
  },
};

const LIVE = {
  generated_at: NOW,
  points: [
    {
      device_id: 'dev_alpha',
      recorded_at: NOW,
      received_at: NOW,
      latitude: 51.5072,
      longitude: -0.1276,
      accuracy_m: 22,
      stale: false,
      expires_at: '2026-12-15T07:01:30.000Z',
    },
  ],
};

const PLACE = {
  id: 'place_home',
  owner_id: ME.owner_id,
  name: 'Fixture Place',
  description: 'Audit fixture geofence',
  geometry: {
    type: 'Polygon',
    coordinates: [
      [
        [-0.13, 51.5],
        [-0.12, 51.5],
        [-0.12, 51.51],
        [-0.13, 51.51],
        [-0.13, 51.5],
      ],
    ],
  },
  center: { latitude: 51.5072, longitude: -0.1276 },
  radius_m: 150,
  triggers: ['enter', 'exit'],
  enabled: true,
  created_at: NOW,
  updated_at: NOW,
};

const TRIP = {
  id: 'trip_sample',
  owner_id: ME.owner_id,
  device_id: 'dev_alpha',
  status: 'stopped',
  started_at: '2026-12-15T06:40:00.000Z',
  ended_at: NOW,
  distance_m: 1200,
  point_count: 2,
  retention_until: '2027-03-15T00:00:00.000Z',
  created_at: NOW,
};

const TRIP_POINTS = {
  trip_id: 'trip_sample',
  points: [
    {
      time: '2026-12-15T06:40:00.000Z',
      trip_id: 'trip_sample',
      device_id: 'dev_alpha',
      latitude: 51.5072,
      longitude: -0.1276,
      accuracy_m: 18,
      recorded_at: '2026-12-15T06:40:00.000Z',
      received_at: '2026-12-15T06:40:01.000Z',
    },
    {
      time: NOW,
      trip_id: 'trip_sample',
      device_id: 'dev_alpha',
      latitude: 51.508,
      longitude: -0.128,
      accuracy_m: 20,
      recorded_at: NOW,
      received_at: NOW,
    },
  ],
};

function json(route, status, body) {
  const headers = { 'content-type': 'application/json' };
  if (status === 204) {
    return route.fulfill({ status, headers, body: '' });
  }
  return route.fulfill({
    status,
    headers,
    body: JSON.stringify(body),
  });
}

async function handleApi(route, mode) {
  const req = route.request();
  const url = new URL(req.url());
  const pathName = url.pathname;
  const method = req.method();

  if (mode === 'down') {
    await route.continue();
    return;
  }

  if (pathName === '/api/v1/auth/me' && method === 'GET') return json(route, 200, ME);
  if (pathName === '/api/v1/auth/me' && method === 'PATCH') {
    return json(route, 200, { ...ME, display_name: 'Audit Owner' });
  }
  if (pathName === '/api/v1/auth/login/options') {
    return json(route, 200, { ceremonyId: 'cer_audit_fixture', options: { timeout: 60000 } });
  }
  if (pathName === '/api/v1/auth/login/verify') {
    return json(route, 200, {
      sessionId: ME.session_id,
      expiresAt: '2026-12-15T19:00:00.000Z',
      stepUp: true,
    });
  }
  if (pathName === '/api/v1/auth/logout') return json(route, 204, null);
  if (pathName === '/api/v1/auth/recovery') return json(route, 200, ME);
  if (pathName === '/api/v1/auth/setup') {
    return json(route, 200, {
      ownerId: ME.owner_id,
      sessionId: ME.session_id,
      expiresAt: '2026-12-15T19:00:00.000Z',
      recoveryCodes: ['AUDIT-RECOVERY-CODE-1', 'AUDIT-RECOVERY-CODE-2'],
    });
  }
  if (pathName === '/api/v1/auth/credentials') {
    return json(route, 200, {
      credentials: [
        {
          id: 'cred_audit',
          friendly_name: 'Audit passkey',
          created_at: NOW,
          last_used_at: NOW,
        },
      ],
    });
  }
  if (pathName === '/api/v1/auth/register/options') {
    return json(route, 200, { ceremonyId: 'reg_audit_fixture' });
  }
  if (pathName === '/api/v1/sessions' && method === 'GET') {
    return json(route, 200, {
      sessions: [
        {
          id: ME.session_id,
          created_at: NOW,
          expires_at: '2026-12-15T19:00:00.000Z',
          step_up_active: false,
          current: true,
        },
      ],
    });
  }
  if (pathName.startsWith('/api/v1/sessions/') && method === 'DELETE') {
    return json(route, 200, { status: 'revoked' });
  }

  if (mode === 'auth-only') {
    return json(route, 503, {
      error: {
        code: 'unavailable',
        message: 'core-api unreachable (audit harness: data APIs left down)',
      },
    });
  }

  if (pathName === '/api/v1/devices' && method === 'GET') {
    return json(route, 200, { devices: [DEVICE] });
  }
  if (pathName === '/api/v1/devices/dev_alpha' && method === 'GET') return json(route, 200, DEVICE);
  if (pathName === '/api/v1/devices/enroll/start') {
    return json(route, 200, {
      device: { ...DEVICE, id: 'dev_enroll', label: 'This device', status: 'pending' },
      enrollment_id: 'enr_audit_fixture',
      enrollment_code: 'enroll-code-audit-fixture',
      expires_at: '2026-12-15T08:00:00.000Z',
    });
  }
  if (pathName === '/api/v1/devices/enroll/confirm') {
    return json(route, 200, { ...DEVICE, label: 'This device' });
  }
  if (pathName === '/api/v1/locations/live') return json(route, 200, LIVE);
  if (pathName === '/api/v1/geofences' && method === 'GET') {
    return json(route, 200, { geofences: [PLACE] });
  }
  if (pathName === '/api/v1/geofences' && method === 'POST') {
    return json(route, 200, { ...PLACE, id: 'place_created', name: 'Home' });
  }
  if (pathName === '/api/v1/geofences/place_home') return json(route, 200, PLACE);
  if (pathName === '/api/v1/trips' && method === 'GET') return json(route, 200, { trips: [TRIP] });
  if (pathName === '/api/v1/trips/trip_sample' && method === 'GET') return json(route, 200, TRIP);
  if (pathName === '/api/v1/trips/trip_sample/points') return json(route, 200, TRIP_POINTS);
  if (pathName === '/api/v1/alerts' && method === 'GET') {
    return json(route, 200, {
      alerts: [
        {
          id: 'alert_fixture',
          owner_id: ME.owner_id,
          device_id: 'dev_alpha',
          kind: 'geofence_enter',
          severity: 'warning',
          title: 'Entered fixture place',
          body: 'Presence event. Fixture body contains no coordinates.',
          created_at: NOW,
        },
      ],
    });
  }
  if (pathName === '/api/v1/alerts/alert_fixture/ack') {
    return json(route, 200, { id: 'alert_fixture', acked_at: NOW });
  }
  if (pathName === '/api/v1/consents' && method === 'GET') {
    return json(route, 200, {
      consents: [
        { purpose: 'live_tracking', granted: false, version: '1' },
        { purpose: 'trip_recording', granted: false, version: '1' },
        { purpose: 'camara_enrichment', granted: false, version: '1' },
        { purpose: 'notifications', granted: true, version: '1' },
        { purpose: 'notifications_geofence', granted: false, version: '1' },
      ],
    });
  }
  if (pathName === '/api/v1/consents' && method === 'PUT') {
    return json(route, 200, { purpose: 'live_tracking', granted: true, version: '1' });
  }
  if (pathName === '/api/v1/sessions/start' || pathName === '/api/v1/sessions/pause' || pathName === '/api/v1/sessions/stop') {
    let body = {};
    try {
      body = req.postDataJSON() ?? {};
    } catch {
      body = {};
    }
    return json(route, 200, {
      device_id: body.device_id ?? 'dev_alpha',
      live: pathName.endsWith('/stop') ? false : true,
      recording: Boolean(body.record),
      started_at: NOW,
    });
  }
  if (pathName === '/api/v1/admin/health') {
    return json(route, 200, {
      status: 'degraded',
      checked_at: NOW,
      version: 'audit-fixture',
      components: [
        { name: 'core-api', status: 'ok', latency_ms: 12 },
        { name: 'postgres', status: 'down', detail: 'fixture' },
      ],
    });
  }
  if (pathName === '/api/v1/admin/carriers') {
    return json(route, 200, {
      mode: 'simulator',
      label_policy: 'Simulated evidence must stay labeled Simulated.',
      upstream_status: 'unset',
    });
  }
  if (pathName === '/api/v1/admin/metrics') {
    return json(route, 200, {
      window_start: '2026-12-15T06:00:00.000Z',
      window_end: NOW,
      ingest_points_per_sec: 0,
      live_ws_clients: 1,
      alert_rate_per_hour: 0,
      webhook_failures: 0,
    });
  }
  if (pathName === '/api/v1/admin/subscriptions') return json(route, 200, { subscriptions: [] });
  if (pathName === '/api/v1/admin/events') return json(route, 200, { events: [] });
  if (pathName === '/api/v1/admin/audit') {
    return json(route, 200, { events: [], chain_status: 'unverified' });
  }
  if (pathName === '/api/v1/admin/backups') return json(route, 200, { backups: [] });
  if (pathName === '/api/v1/admin/config') {
    return json(route, 200, {
      live_location_ttl_seconds: 90,
      trip_retention_days: 90,
      audit_retention_days: 365,
      backup_retention_days: 30,
      camara_mode: 'simulator',
      secrets_configured: { camara: false },
    });
  }

  return json(route, 404, { error: { code: 'audit_unmocked', message: pathName } });
}

function attachWatchers(page, bucket) {
  page.on('console', (msg) => {
    const text = msg.text();
    bucket.console.push({ type: msg.type(), text: text.slice(0, 400) });
  });
  page.on('pageerror', (err) => {
    bucket.pageErrors.push(String(err).slice(0, 500));
  });
  page.on('request', (req) => {
    const u = req.url();
    if (/openstreetmap|pmtiles|\.pmtiles|tile\.|basemaps|maptiler|carto/i.test(u)) {
      if (bucket.tiles.length < 12) bucket.tiles.push(u.slice(0, 240));
      bucket.tileCount += 1;
    }
  });
}

async function settle(page, label) {
  await page.waitForLoadState('domcontentloaded').catch(() => {});
  await page
    .waitForFunction(
      () => {
        const t = document.body?.innerText ?? '';
        return t.length > 8 && !t.includes('Checking session');
      },
      { timeout: 8000 },
    )
    .catch(() => {});
  if (/map|place-new|trip-detail|place-editor/.test(label)) {
    await page.waitForSelector('canvas, .maplibregl-canvas', { timeout: 7000 }).catch(() => {});
    await page.waitForTimeout(1000);
  } else {
    await page.waitForTimeout(250);
  }
}

async function pageFacts(page) {
  return page.evaluate(() => {
    const text = document.body?.innerText ?? '';
    const headings = [...document.querySelectorAll('h1')].map((h) => h.textContent?.trim() ?? '');
    const mains = document.querySelectorAll('main').length;
    const navs = [...document.querySelectorAll('nav')].map((n) => n.getAttribute('aria-label'));
    const overflow = document.documentElement.scrollWidth - window.innerWidth;
    const coordLike = text.match(/-?\d{1,3}\.\d{4,}/g) ?? [];
    const switcher = document.querySelector('[aria-label="Demo view state"]');
    const buttons = [...document.querySelectorAll('button, a, [role="switch"]')]
      .map((el) => {
        const r = el.getBoundingClientRect();
        const cs = getComputedStyle(el);
        if (r.width < 1 || r.height < 1 || cs.visibility === 'hidden' || cs.display === 'none') {
          return null;
        }
        const name = (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 80);
        return { name, w: Math.round(r.width), h: Math.round(r.height), tag: el.tagName };
      })
      .filter(Boolean);
    const smallTargets = buttons.filter((b) => b.w < 24 || b.h < 24).slice(0, 25);
    const canvas = document.querySelector('canvas');
    const canvasTab = canvas ? canvas.getAttribute('tabindex') : null;
    const mapControls = document.querySelectorAll('.maplibregl-ctrl button').length;
    return {
      title: document.title,
      href: location.href,
      h1: headings,
      mainCount: mains,
      navs,
      overflow,
      coordLike: coordLike.slice(0, 8),
      textSample: text.replace(/\s+/g, ' ').slice(0, 500),
      switcher: Boolean(switcher),
      smallTargets,
      canvas: Boolean(canvas),
      canvasTab,
      mapControls,
      theme: document.documentElement.dataset.theme ?? null,
      reduced: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
    };
  });
}

async function runAxe(page) {
  const results = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
    .analyze();
  const byImpact = {};
  for (const v of results.violations) {
    const impact = v.impact ?? 'unknown';
    byImpact[impact] = (byImpact[impact] ?? 0) + 1;
  }
  return {
    violationCount: results.violations.length,
    nodeCount: results.violations.reduce((n, v) => n + v.nodes.length, 0),
    byImpact,
    incompleteCount: results.incomplete.length,
    rules: results.violations.map((v) => ({
      id: v.id,
      impact: v.impact,
      help: v.help,
      wcag: (v.tags ?? []).filter((t) => /wcag|best-practice|cat\./.test(t)),
      nodes: v.nodes.length,
      targets: v.nodes.slice(0, 3).map((n) => n.target),
      html: v.nodes.slice(0, 1).map((n) => (n.html ?? '').slice(0, 180)),
    })),
  };
}

async function capture(page, spec) {
  const { app, id, url, width, mode } = spec;
  const name = slug([app, mode, id, String(width)]);
  const file = path.join(SHOTS, `${name}.jpg`);
  const bucket = page.__bucket;
  const beforeTiles = bucket.tileCount;
  const beforeConsole = bucket.console.length;
  const beforeErrors = bucket.pageErrors.length;
  let axe = null;
  let facts = null;
  let error = null;
  try {
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 20000 });
    await settle(page, id);
    facts = await pageFacts(page);
    axe = await runAxe(page);
    await page.screenshot({ path: file, type: 'jpeg', quality: 55, fullPage: true });
  } catch (err) {
    error = String(err).slice(0, 500);
    try {
      await page.screenshot({ path: file, type: 'jpeg', quality: 50, fullPage: false });
    } catch {
      /* ignore */
    }
  }
  const rec = {
    app,
    mode,
    id,
    url,
    width,
    screenshot: path.relative(OUT, file),
    error,
    facts,
    axe,
    newTiles: bucket.tiles.slice(-8),
    tileDelta: bucket.tileCount - beforeTiles,
    console: bucket.console.slice(beforeConsole).slice(0, 15),
    pageErrors: bucket.pageErrors.slice(beforeErrors).slice(0, 8),
  };
  records.push(rec);
  process.stdout.write(`• ${app} ${mode} ${id} @${width} axe=${axe?.violationCount ?? 'err'}\n`);
  return rec;
}

async function focusWalk(page, steps = 10) {
  const seen = [];
  for (let i = 0; i < steps; i += 1) {
    await page.keyboard.press('Tab');
    const info = await page.evaluate(() => {
      const el = document.activeElement;
      if (!el || el === document.body) return { tag: 'BODY' };
      const cs = getComputedStyle(el);
      const r = el.getBoundingClientRect();
      return {
        tag: el.tagName,
        name: (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 70),
        outline: `${cs.outlineStyle} ${cs.outlineWidth} ${cs.outlineColor}`,
        shadow: cs.boxShadow.slice(0, 160),
        w: Math.round(r.width),
        h: Math.round(r.height),
      };
    });
    seen.push(info);
  }
  return seen;
}

async function unlockAdmin(page) {
  await page.goto(`${ADMIN}/admin/health`, { waitUntil: 'domcontentloaded' });
  await settle(page, 'step-up');
  const button = page.getByRole('button', { name: /Verify with passkey/i });
  if (await button.count()) {
    await button.click();
  }
  try {
    await page.waitForURL((u) => !String(u).includes('/admin/step-up'), { timeout: 8000 });
    await settle(page, 'health');
    return { ok: true, url: page.url(), h1: await page.locator('h1').allTextContents() };
  } catch {
    const text = await page.locator('body').innerText().catch(() => '');
    return { ok: false, url: page.url(), text: text.slice(0, 400) };
  }
}

async function withContext(browser, opts, fn) {
  const context = await browser.newContext({
    viewport: { width: opts.width ?? 1280, height: heightFor(opts.width ?? 1280) },
    deviceScaleFactor: 1,
    timezoneId: 'UTC',
    locale: 'en-US',
    storageState: opts.storageState,
    reducedMotion: opts.reducedMotion ?? 'no-preference',
    colorScheme: opts.colorScheme ?? 'dark',
    serviceWorkers: 'allow',
  });
  if (opts.theme) {
    await context.addInitScript((theme) => {
      try {
        localStorage.setItem('geo-theme', theme);
      } catch {
        /* ignore */
      }
    }, opts.theme);
  }
  await context.addInitScript(() => {
    window.__geoVitals = { lcp: 0, cls: 0, tbt: 0, longTasks: 0 };
    try {
      new PerformanceObserver((list) => {
        const entries = list.getEntries();
        const last = entries[entries.length - 1];
        if (last) window.__geoVitals.lcp = last.startTime;
      }).observe({ type: 'largest-contentful-light', buffered: true });
    } catch {
      /* typo guard below */
    }
    try {
      new PerformanceObserver((list) => {
        const entries = list.getEntries();
        const last = entries[entries.length - 1];
        if (last) window.__geoVitals.lcp = last.startTime;
      }).observe({ type: 'largest-contentful-paint', buffered: true });
    } catch {
      /* unsupported */
    }
    try {
      new PerformanceObserver((list) => {
        for (const e of list.getEntries()) {
          if (!e.hadRecentInput) window.__geoVitals.cls += e.value;
        }
      }).observe({ type: 'layout-shift', buffered: true });
    } catch {
      /* unsupported */
    }
    try {
      new PerformanceObserver((list) => {
        for (const e of list.getEntries()) {
          window.__geoVitals.longTasks += 1;
          window.__geoVitals.tbt += Math.max(0, e.duration - 50);
        }
      }).observe({ type: 'longtask', buffered: true });
    } catch {
      /* unsupported */
    }
  });
  if (opts.mode === 'auth-only' || opts.mode === 'fixture') {
    await context.route('**/api/**', (route) => handleApi(route, opts.mode));
  }
  const page = await context.newPage();
  const bucket = { console: [], pageErrors: [], tiles: [], tileCount: 0 };
  page.__bucket = bucket;
  attachWatchers(page, bucket);
  try {
    await fn(page, context);
  } finally {
    await context.close();
  }
}

async function sweep(browser, app, base, routes, mode, extra = {}) {
  for (const width of WIDTHS) {
    await withContext(browser, { width, mode, ...extra }, async (page) => {
      await page.setViewportSize({ width, height: heightFor(width) });
      for (const [id, routePath] of routes) {
        await capture(page, {
          app,
          id,
          url: `${base}${routePath}`,
          width,
          mode,
        });
      }
    });
  }
}

async function readVitals(page) {
  await page.waitForTimeout(600);
  return page.evaluate(() => ({ ...(window.__geoVitals ?? {}), href: location.href, title: document.title }));
}

function redact(value) {
  const token = process.env.GEO_OWNER_BOOTSTRAP_TOKEN || '';
  let text = typeof value === 'string' ? value : JSON.stringify(value ?? '');
  if (token) text = text.split(token).join('[bootstrap]');
  text = text.replace(/[A-Za-z0-9_\-]{24,}/g, '[secret]');
  return text.slice(0, 800);
}

async function maskSecrets(page) {
  await page
    .evaluate(() => {
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
      const tokenish = /[A-Za-z0-9_\-]{24,}/g;
      let node = walker.nextNode();
      while (node) {
        if (tokenish.test(node.textContent || '')) {
          tokenish.lastIndex = 0;
          node.textContent = (node.textContent || '').replace(tokenish, '[redacted]');
        }
        tokenish.lastIndex = 0;
        node = walker.nextNode();
      }
    })
    .catch(() => {});
}

async function runLive(browser) {
  const statePath = '/tmp/geo-ux-audit-auth.json';
  await sweep(browser, 'public', PUBLIC, publicRoutes, 'live');
  await sweep(browser, 'public', PUBLIC, publicStates, 'live');
  await sweep(browser, 'user', USER, userRoutes, 'live-anon');
  await sweep(browser, 'admin', ADMIN, adminRoutes, 'live-anon');

  await withContext(browser, { width: 1280, mode: 'live' }, async (page, context) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`${PUBLIC}/setup`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'setup');
    const token = process.env.GEO_OWNER_BOOTSTRAP_TOKEN || '';
    if (!token) throw new Error('GEO_OWNER_BOOTSTRAP_TOKEN missing');
    const create = page.getByRole('button', { name: /Create owner/i });
    if (await create.count()) {
      await page.locator('input').nth(0).fill(token);
      await page.locator('input').nth(1).fill('Soak Owner');
      await create.click();
      await page.waitForTimeout(1500);
    } else {
      await page.goto(`${PUBLIC}/login`, { waitUntil: 'domcontentloaded' });
      await settle(page, 'login');
      await page.getByRole('button', { name: /Continue with passkey/i }).click();
      await page.waitForTimeout(2500);
    }
    const raw = await page.locator('body').innerText();
    probes.push({
      kind: 'live-setup',
      url: page.url(),
      title: await page.title(),
      showsRecovery: /recovery code/i.test(raw),
      text: redact(raw),
    });
    await maskSecrets(page);
    const file = path.join(SHOTS, 'public__live__setup-codes__1280.jpg');
    await page.screenshot({ path: file, type: 'jpeg', quality: 55, fullPage: true });
    records.push({
      app: 'public',
      mode: 'live',
      id: 'setup-codes',
      url: page.url(),
      width: 1280,
      screenshot: path.relative(OUT, file),
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
    await context.storageState({ path: statePath });
  });

  await sweep(browser, 'user', USER, userRoutes, 'live', { storageState: statePath });
  await sweep(browser, 'user', USER, userStates, 'live', { storageState: statePath });

  for (const width of WIDTHS) {
    await withContext(browser, { width, mode: 'live', storageState: statePath }, async (page) => {
      await page.setViewportSize({ width, height: heightFor(width) });
      const unlocked = await unlockAdmin(page);
      probes.push({
        kind: 'live-admin-unlock',
        width,
        ok: unlocked.ok,
        url: unlocked.url,
        h1: unlocked.h1,
        text: redact(unlocked.text || ''),
      });
      if (!unlocked.ok) {
        await capture(page, { app: 'admin', id: 'step-up-failed', url: page.url(), width, mode: 'live' });
        return;
      }
      for (const [id, routePath] of adminRoutes) {
        if (id === 'step-up') continue;
        const navLabel = {
          overview: 'Overview',
          health: 'Health',
          carriers: 'Carriers',
          subscriptions: 'Subscriptions',
          events: 'Events',
          metrics: 'Metrics',
          audit: 'Audit',
          backups: 'Backups',
          config: 'Config',
        }[id];
        if (!navLabel) {
          probes.push({ kind: 'admin-no-nav-link', id, width, url: page.url() });
          continue;
        }
        const link = page.getByRole('link', { name: navLabel, exact: true });
        if (await link.count()) {
          try {
            await link.first().click({ timeout: 8000 });
            await settle(page, id);
          } catch (err) {
            probes.push({ kind: 'admin-nav-click-failed', id, width, error: String(err).slice(0, 180) });
          }
        }
        const name = slug(['admin', 'live', id, String(width)]);
        const file = path.join(SHOTS, `${name}.jpg`);
        let facts = null;
        let axe = null;
        let error = null;
        try {
          facts = await pageFacts(page);
          axe = await runAxe(page);
          await page.screenshot({ path: file, type: 'jpeg', quality: 55, fullPage: true });
        } catch (err) {
          error = String(err).slice(0, 300);
        }
        records.push({
          app: 'admin',
          mode: 'live',
          id,
          url: page.url(),
          width,
          screenshot: path.relative(OUT, file),
          error,
          facts,
          axe,
          newTiles: page.__bucket.tiles.slice(0, 4),
          tileDelta: 0,
          console: page.__bucket.console.slice(-6),
          pageErrors: page.__bucket.pageErrors.slice(-4),
        });
        process.stdout.write(`• admin live ${id} @${width} axe=${axe?.violationCount ?? 'err'} h1=${(facts?.h1 || []).join('|')}\n`);
      }
      if (width === 1280) {
        await page.reload({ waitUntil: 'domcontentloaded' });
        await settle(page, 'step-up');
        probes.push({
          kind: 'admin-reload',
          mode: 'live',
          width,
          url: page.url(),
          h1: await page.locator('h1').allTextContents(),
        });
      }
    });
  }

  await withContext(browser, { width: 1280, mode: 'live' }, async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`${PUBLIC}/login`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'login');
    probes.push({ kind: 'live-login-focus', walk: await focusWalk(page, 8) });
    await page.getByRole('button', { name: /Continue with passkey/i }).click();
    await page.waitForTimeout(2500);
    const raw = await page.locator('body').innerText();
    probes.push({ kind: 'live-login', url: page.url(), title: await page.title(), text: redact(raw) });
    await maskSecrets(page);
    const file = path.join(SHOTS, 'public__live__login-result__1280.jpg');
    await page.screenshot({ path: file, type: 'jpeg', quality: 55, fullPage: true });
    records.push({
      app: 'public',
      mode: 'live',
      id: 'login-result',
      url: page.url(),
      width: 1280,
      screenshot: path.relative(OUT, file),
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
  });

  await withContext(browser, { width: 1280, mode: 'live', storageState: statePath }, async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`${USER}/app/map`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'map');
    const facts = await pageFacts(page);
    const canvas = page.locator('canvas').first();
    if (await canvas.count()) {
      const box = await canvas.boundingBox();
      if (box) {
        await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + 90, box.y + 50);
        await page.mouse.up();
        await page.mouse.wheel(0, -180);
        await page.waitForTimeout(700);
      }
    }
    probes.push({
      kind: 'live-map',
      switcher: facts.switcher,
      canvasTab: facts.canvasTab,
      mapControls: facts.mapControls,
      tiles: page.__bucket.tiles.slice(0, 6),
      tileCount: page.__bucket.tileCount,
      text: redact(facts.textSample),
      url: page.url(),
      title: facts.title,
    });
    if (await page.getByRole('button', { name: 'Record trip' }).count()) {
      await page.getByRole('button', { name: 'Record trip' }).click();
      await page.waitForTimeout(400);
    }
    await page.screenshot({
      path: path.join(SHOTS, 'user__live__map-recording__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    records.push({
      app: 'user',
      mode: 'live',
      id: 'map-recording',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__live__map-recording__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
      newTiles: page.__bucket.tiles.slice(0, 6),
    });
    probes.push({ kind: 'live-map-focus', walk: await focusWalk(page, 10) });
    if (await page.getByRole('button', { name: 'Devices' }).count()) {
      await page.getByRole('button', { name: 'Devices' }).click();
      await page.waitForTimeout(300);
      probes.push({ kind: 'live-map-sheet', dialogs: await page.getByRole('dialog').count() });
      await page.screenshot({
        path: path.join(SHOTS, 'user__live__map-devices-sheet__1280.jpg'),
        type: 'jpeg',
        quality: 55,
        fullPage: false,
      });
      await page.keyboard.press('Escape');
      probes.push({ kind: 'live-map-sheet-escape', dialogs: await page.getByRole('dialog').count() });
    }
    if (await page.getByRole('button', { name: 'Start live' }).count()) {
      await page.getByRole('button', { name: 'Start live' }).click();
      await page.waitForTimeout(700);
      probes.push({ kind: 'live-geo', text: redact(await page.locator('body').innerText()) });
    }

    await page.goto(`${USER}/app/places/new`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'place-new');
    probes.push({
      kind: 'live-place-editor',
      url: page.url(),
      title: await page.title(),
      text: redact(await page.locator('body').innerText()),
      tiles: page.__bucket.tiles.filter((t) => /openstreetmap|pmtiles/i.test(t)).slice(0, 5),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__live__place-editor__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'live',
      id: 'place-editor-observed',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__live__place-editor__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
      newTiles: page.__bucket.tiles.slice(0, 6),
    });
    const center = page.getByLabel('Center coordinates');
    if (await center.count()) {
      await center.fill('51.50000, -0.12000');
      await page.getByLabel('Radius meters').fill('180');
      probes.push({
        kind: 'live-place-keyboard',
        center: await center.inputValue(),
        radius: await page.getByLabel('Radius meters').inputValue(),
      });
      await page.getByRole('button', { name: 'Save place' }).click();
      await page.waitForTimeout(1200);
      probes.push({ kind: 'live-place-save', url: page.url(), text: redact(await page.locator('body').innerText()) });
      await maskSecrets(page);
      await page.screenshot({
        path: path.join(SHOTS, 'user__live__place-saved__1280.jpg'),
        type: 'jpeg',
        quality: 55,
        fullPage: true,
      });
    }

    await page.goto(`${USER}/app/enroll`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'enroll');
    if (await page.getByRole('button', { name: /Start enrollment/i }).count()) {
      await page.getByRole('button', { name: /Start enrollment/i }).click();
      await page.waitForTimeout(800);
    }
    probes.push({
      kind: 'live-enroll',
      url: page.url(),
      title: await page.title(),
      text: redact(await page.locator('body').innerText()),
    });
    await maskSecrets(page);
    await page.screenshot({ path: path.join(SHOTS, 'user__live__enroll__1280.jpg'), type: 'jpeg', quality: 55, fullPage: true });
    records.push({
      app: 'user',
      mode: 'live',
      id: 'enroll-code',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__live__enroll__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });

    await page.goto(`${USER}/app/settings`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'settings');
    const nameInput = page.locator('input').first();
    if (await nameInput.count()) {
      await nameInput.fill('A');
      const save = page.getByRole('button', { name: 'Save' });
      if (await save.isEnabled().catch(() => false)) await save.click();
      await page.waitForTimeout(300);
      probes.push({ kind: 'live-settings-validation', text: redact(await page.locator('body').innerText()) });
      await page.screenshot({
        path: path.join(SHOTS, 'user__live__settings-validation__1280.jpg'),
        type: 'jpeg',
        quality: 55,
        fullPage: true,
      });
    }

    await page.goto(`${USER}/app`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    await page.waitForTimeout(400);
    probes.push({ kind: 'live-user-home-vitals', vitals: await readVitals(page) });
    await page.goto(`${PUBLIC}/`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    probes.push({ kind: 'live-public-home-vitals', vitals: await readVitals(page) });
  });

  await withContext(browser, { width: 360, mode: 'live', storageState: statePath }, async (page) => {
    await page.setViewportSize({ width: 360, height: 800 });
    await page.goto(`${USER}/app/map`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'map');
    const facts = await pageFacts(page);
    probes.push({
      kind: 'live-map-360',
      overflow: facts.overflow,
      smallTargets: facts.smallTargets,
      switcher: facts.switcher,
      h1: facts.h1,
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__live__map-interaction__360.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    records.push({
      app: 'user',
      mode: 'live',
      id: 'map-interaction',
      url: page.url(),
      width: 360,
      screenshot: 'screenshots/user__live__map-interaction__360.jpg',
      facts,
      axe: await runAxe(page),
    });
    await page.goto(`${USER}/app/places/new`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'place-new');
    await page.screenshot({
      path: path.join(SHOTS, 'user__live__place-editor__360.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'live',
      id: 'place-editor-360',
      url: page.url(),
      width: 360,
      screenshot: 'screenshots/user__live__place-editor__360.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
  });
}


async function main() {
  await mkdir(SHOTS, { recursive: true });
  const browser = await chromium.launch({ headless: true });
  const started = new Date().toISOString();

  try {
  if (process.env.AUDIT_MODE === 'live') {
    await runLive(browser);
  } else {
  await sweep(browser, 'public', PUBLIC, publicRoutes, 'down');
  await sweep(browser, 'public', PUBLIC, publicStates, 'down');
  await sweep(browser, 'user', USER, userRoutes, 'down');
  await sweep(browser, 'admin', ADMIN, adminRoutes, 'down');

  await sweep(browser, 'user', USER, userRoutes, 'auth-only');
  await sweep(browser, 'user', USER, userStates, 'fixture');
  await sweep(browser, 'user', USER, userRoutes, 'fixture');

  // Admin: step-up is in-memory, so capture inner pages via one unlocked document per width.
  for (const mode of ['auth-only', 'fixture']) {
    for (const width of WIDTHS) {
      await withContext(browser, { width, mode }, async (page) => {
        await page.setViewportSize({ width, height: heightFor(width) });
        const unlocked = await unlockAdmin(page);
        probes.push({ kind: 'admin-unlock', mode, width, ...unlocked });
        if (!unlocked.ok) {
          await capture(page, {
            app: 'admin',
            id: 'step-up-failed',
            url: page.url(),
            width,
            mode,
          });
          return;
        }
        for (const [id, routePath] of adminRoutes) {
          if (id === 'step-up') continue;
          const link = page.locator(`a[href="${routePath}"]`);
          if (await link.count()) {
            await link.first().click();
            await settle(page, id);
          } else {
            const before = page.url();
            await page.evaluate((href) => {
              window.history.pushState({}, '', href);
              window.dispatchEvent(new PopStateEvent('popstate'));
            }, routePath);
            await page.waitForTimeout(350);
            probes.push({
              kind: 'admin-unlinked-route',
              mode,
              width,
              id,
              before,
              after: page.url(),
              h1: await page.locator('h1').allTextContents(),
            });
          }
          const name = slug(['admin', mode, id, String(width)]);
          const file = path.join(SHOTS, `${name}.jpg`);
          let facts = null;
          let axe = null;
          let error = null;
          try {
            facts = await pageFacts(page);
            axe = await runAxe(page);
            await page.screenshot({ path: file, type: 'jpeg', quality: 55, fullPage: true });
          } catch (err) {
            error = String(err).slice(0, 400);
          }
          records.push({
            app: 'admin',
            mode,
            id,
            url: page.url(),
            width,
            screenshot: path.relative(OUT, file),
            error,
            facts,
            axe,
            newTiles: page.__bucket.tiles.slice(-4),
            tileDelta: 0,
            console: [],
            pageErrors: page.__bucket.pageErrors.slice(-4),
          });
          process.stdout.write(`• admin ${mode} ${id} @${width} axe=${axe?.violationCount ?? 'err'} h1=${facts?.h1?.join('|')}\n`);
        }
        if (width === 1280) {
          await page.reload({ waitUntil: 'domcontentloaded' });
          await settle(page, 'step-up');
          probes.push({
            kind: 'admin-reload',
            mode,
            width,
            url: page.url(),
            h1: await page.locator('h1').allTextContents(),
          });
        }
      });
    }
  }

  // Interaction probes at 360 and 1280.
  await withContext(browser, { width: 1280, mode: 'down' }, async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`${PUBLIC}/setup`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'setup');
    await page.getByRole('button', { name: /Create owner/i }).click();
    await page.waitForTimeout(300);
    probes.push({
      kind: 'setup-empty-submit',
      width: 1280,
      text: (await page.locator('body').innerText()).slice(0, 600),
      url: page.url(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__setup-validation__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    const axe = await runAxe(page);
    records.push({
      app: 'public',
      mode: 'down',
      id: 'setup-validation',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/public__down__setup-validation__1280.jpg',
      facts: await pageFacts(page),
      axe,
    });

    await page.locator('input').nth(0).fill('bootstrap-token-audit');
    await page.locator('input').nth(1).fill('A');
    await page.getByRole('button', { name: /Create owner/i }).click();
    await page.waitForTimeout(400);
    probes.push({
      kind: 'setup-short-name',
      text: (await page.locator('body').innerText()).slice(0, 700),
      url: page.url(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__setup-short-name__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });

    await page.goto(`${PUBLIC}/login`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'login');
    probes.push({ kind: 'login-focus', walk: await focusWalk(page, 8) });
    await page.getByRole('button', { name: /Continue with passkey/i }).click();
    await page.waitForTimeout(1500);
    probes.push({
      kind: 'login-api-down',
      text: (await page.locator('body').innerText()).slice(0, 700),
      url: page.url(),
      title: await page.title(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__login-error__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'public',
      mode: 'down',
      id: 'login-error',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/public__down__login-error__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });

    await page.goto(`${PUBLIC}/recovery`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'recovery');
    await page.getByRole('button', { name: /Verify recovery code/i }).click();
    await page.waitForTimeout(200);
    probes.push({
      kind: 'recovery-empty',
      text: (await page.locator('body').innerText()).slice(0, 400),
    });
    await page.locator('input').fill('short');
    await page.getByRole('button', { name: /Verify recovery code/i }).click();
    await page.waitForTimeout(200);
    probes.push({
      kind: 'recovery-short',
      text: (await page.locator('body').innerText()).slice(0, 400),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__recovery-validation__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    await page.locator('input').fill('recovery-code-audit');
    await page.getByRole('button', { name: /Verify recovery code/i }).click();
    await page.waitForTimeout(1200);
    probes.push({
      kind: 'recovery-api-down',
      text: (await page.locator('body').innerText()).slice(0, 500),
      url: page.url(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__recovery-error__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });

    await page.goto(`${ADMIN}/admin`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'step-up');
    await page.getByRole('button', { name: /Verify with passkey/i }).click();
    await page.waitForTimeout(1500);
    probes.push({
      kind: 'admin-stepup-api-down',
      text: (await page.locator('body').innerText()).slice(0, 600),
      url: page.url(),
      title: await page.title(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'admin__down__step-up-error__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'admin',
      mode: 'down',
      id: 'step-up-error',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/admin__down__step-up-error__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
  });

  await withContext(browser, { width: 1280, mode: 'fixture' }, async (page) => {
    await page.setViewportSize({ width: 1280, height: 900 });

    await page.goto(`${PUBLIC}/setup`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'setup');
    await page.locator('input').nth(0).fill('bootstrap-token-audit');
    await page.locator('input').nth(1).fill('Audit Owner');
    await page.getByRole('button', { name: /Create owner/i }).click();
    await page.waitForTimeout(800);
    const setupText = await page.locator('body').innerText();
    probes.push({
      kind: 'setup-success-codes',
      url: page.url(),
      title: await page.title(),
      showsCodes: setupText.includes('AUDIT-RECOVERY-CODE-1'),
      text: setupText.slice(0, 700),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'public__fixture__setup-codes__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'public',
      mode: 'fixture',
      id: 'setup-codes',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/public__fixture__setup-codes__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });

    await page.goto(`${USER}/app/map`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'map');
    const mapBefore = await pageFacts(page);
    const tilesBefore = page.__bucket.tiles.slice();
    const canvas = page.locator('canvas').first();
    if (await canvas.count()) {
      const box = await canvas.boundingBox();
      if (box) {
        await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        await page.mouse.down();
        await page.mouse.move(box.x + box.width / 2 + 80, box.y + box.height / 2 + 40);
        await page.mouse.up();
        await page.mouse.wheel(0, -200);
      }
    }
    await page.waitForTimeout(800);
    const zoomIn = page.locator('.maplibregl-ctrl-zoom-in');
    probes.push({
      kind: 'map-controls',
      zoomButtons: await zoomIn.count(),
      canvasTabindex: mapBefore.canvasTab,
      mapControlButtons: mapBefore.mapControls,
      tiles: tilesBefore.slice(0, 6),
      tileCount: page.__bucket.tileCount,
      switcher: mapBefore.switcher,
    });
    if (await zoomIn.count()) {
      await zoomIn.focus();
      await page.keyboard.press('Enter');
    }
    await page.getByRole('button', { name: 'Record trip' }).click();
    await page.waitForTimeout(500);
    probes.push({
      kind: 'map-record',
      text: (await page.locator('body').innerText()).slice(0, 800),
      url: page.url(),
      title: await page.title(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__map-recording__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'map-recording',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__fixture__map-recording__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
      newTiles: page.__bucket.tiles.slice(0, 8),
    });
    probes.push({ kind: 'map-focus', walk: await focusWalk(page, 12) });
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('Equal');
    await page.getByRole('button', { name: 'Devices' }).click();
    await page.waitForTimeout(400);
    const dialog = page.getByRole('dialog');
    probes.push({
      kind: 'map-sheet',
      dialog: await dialog.count(),
      text: (await page.locator('body').innerText()).slice(0, 600),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__map-devices-sheet__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'map-devices-sheet',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__fixture__map-devices-sheet__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
    await page.keyboard.press('Escape');
    await page.waitForTimeout(200);
    probes.push({ kind: 'map-sheet-escape', dialogAfter: await page.getByRole('dialog').count() });

    await page.getByRole('button', { name: 'Start live' }).click();
    await page.waitForTimeout(800);
    probes.push({
      kind: 'map-start-live-geo-denied',
      text: (await page.locator('body').innerText()).slice(0, 700),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__map-geo-denied__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });

    await page.goto(`${USER}/app/places/new`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'place-new');
    const placeText = await page.locator('body').innerText();
    probes.push({
      kind: 'place-editor-defaults',
      url: page.url(),
      title: await page.title(),
      text: placeText.slice(0, 800),
      tiles: page.__bucket.tiles.filter((t) => /openstreetmap/.test(t)).slice(0, 4),
      pmtiles: page.__bucket.tiles.filter((t) => /pmtiles/i.test(t)).length,
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__place-editor__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'place-editor-observed',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__fixture__place-editor__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
      newTiles: page.__bucket.tiles.slice(0, 8),
    });
    const center = page.getByLabel('Center coordinates');
    await center.fill('51.50000, -0.12000');
    await page.getByLabel('Radius meters').fill('200');
    probes.push({
      kind: 'place-editor-keyboard-alternative',
      center: await center.inputValue(),
      radius: await page.getByLabel('Radius meters').inputValue(),
    });
    const mapBox = await page.locator('canvas').first().boundingBox().catch(() => null);
    if (mapBox) {
      await page.mouse.click(mapBox.x + mapBox.width / 2, mapBox.y + mapBox.height / 2);
      await page.mouse.move(mapBox.x + mapBox.width / 2 + 40, mapBox.y + mapBox.height / 2 + 30);
      await page.mouse.down();
      await page.mouse.move(mapBox.x + mapBox.width / 2 + 90, mapBox.y + mapBox.height / 2 + 70);
      await page.mouse.up();
      await page.waitForTimeout(400);
    }
    probes.push({
      kind: 'place-editor-after-draw',
      center: await center.inputValue(),
      radius: await page.getByLabel('Radius meters').inputValue(),
      drawButtons: await page.locator('[class*="terra"], [aria-label*="draw" i], [aria-label*="circle" i]').count(),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__place-editor-draw__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });

    await page.goto(`${USER}/app/settings`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'settings');
    await page.locator('input').first().fill('A');
    await page.getByRole('button', { name: 'Save' }).click();
    await page.waitForTimeout(300);
    probes.push({
      kind: 'settings-invalid-name',
      text: (await page.locator('body').innerText()).slice(0, 500),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__settings-validation__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    await page.getByRole('button', { name: /^Theme/ }).click();
    await page.waitForTimeout(200);
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__theme-menu__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    probes.push({
      kind: 'theme-menu',
      text: (await page.locator('body').innerText()).slice(0, 400),
    });

    await page.goto(`${USER}/app/enroll`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'enroll');
    await page.getByRole('button', { name: /Start enrollment/i }).click();
    await page.waitForTimeout(500);
    probes.push({
      kind: 'enroll-started',
      url: page.url(),
      title: await page.title(),
      text: (await page.locator('body').innerText()).slice(0, 700),
    });
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__enroll-code__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'enroll-code',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__fixture__enroll-code__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });

    await page.goto(`${USER}/app/privacy`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'privacy');
    const sw = page.getByRole('switch', { name: 'Live tracking' });
    probes.push({ kind: 'privacy-switch-before', checked: await sw.getAttribute('aria-checked'), w: (await sw.boundingBox()) });
    await sw.click();
    await page.waitForTimeout(300);
    probes.push({
      kind: 'privacy-switch-after',
      checked: await sw.getAttribute('aria-checked'),
      text: (await page.locator('body').innerText()).slice(0, 500),
    });

    await page.goto(`${USER}/app/alerts`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'alerts');
    await page.getByRole('button', { name: 'Acknowledge' }).click();
    await page.waitForTimeout(400);
    probes.push({
      kind: 'alert-ack',
      text: (await page.locator('body').innerText()).slice(0, 400),
    });

    const vitalsPage = page;
    await vitalsPage.goto(`${USER}/app`, { waitUntil: 'domcontentloaded' });
    await settle(vitalsPage, 'home');
    await vitalsPage.getByRole('link', { name: 'Map' }).click();
    await page.waitForTimeout(400);
    const events = await page.evaluate(() =>
      performance
        .getEntriesByType('event')
        .slice(-6)
        .map((e) => ({ name: e.name, duration: Math.round(e.duration) })),
    );
    probes.push({ kind: 'user-home-vitals', vitals: await readVitals(page), events });

    await page.goto(`${PUBLIC}/`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    probes.push({ kind: 'public-home-vitals', vitals: await readVitals(page) });
  });

  await withContext(browser, { width: 360, mode: 'fixture' }, async (page) => {
    await page.setViewportSize({ width: 360, height: 800 });
    await page.goto(`${USER}/app/map`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'map');
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__map-interaction__360.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: false,
    });
    const facts = await pageFacts(page);
    probes.push({
      kind: 'map-360',
      overflow: facts.overflow,
      smallTargets: facts.smallTargets,
      switcher: facts.switcher,
      h1: facts.h1,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'map-interaction',
      url: page.url(),
      width: 360,
      screenshot: 'screenshots/user__fixture__map-interaction__360.jpg',
      facts,
      axe: await runAxe(page),
    });
    await page.goto(`${USER}/app/places/new`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'place-new');
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__place-editor__360.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'fixture',
      id: 'place-editor-360',
      url: page.url(),
      width: 360,
      screenshot: 'screenshots/user__fixture__place-editor__360.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
    await page.goto(`${ADMIN}/admin/subscriptions`, { waitUntil: 'domcontentloaded' });
    const unlocked = await unlockAdmin(page);
    if (unlocked.ok) {
      const link = page.locator('a[href="/admin/subscriptions"]');
      if (await link.count()) await link.first().click();
      await settle(page, 'subscriptions');
      const subFacts = await pageFacts(page);
      probes.push({ kind: 'admin-subscriptions-360', overflow: subFacts.overflow, h1: subFacts.h1, smallTargets: subFacts.smallTargets });
      await page.screenshot({
        path: path.join(SHOTS, 'admin__fixture__subscriptions-mobile__360.jpg'),
        type: 'jpeg',
        quality: 55,
        fullPage: true,
      });
    }
  });

  }

  await withContext(browser, { width: 1280, mode: 'down', theme: 'light', colorScheme: 'light' }, async (page) => {
    await page.goto(`${PUBLIC}/`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    const facts = await pageFacts(page);
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__home-light__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'public',
      mode: 'light',
      id: 'home',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/public__down__home-light__1280.jpg',
      facts,
      axe: await runAxe(page),
    });
    await page.goto(`${PUBLIC}/login`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'login');
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__login-light__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'public',
      mode: 'light',
      id: 'login',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/public__down__login-light__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
  });

  await withContext(browser, { width: 1280, mode: 'fixture', theme: 'light', colorScheme: 'light' }, async (page) => {
    await page.goto(`${USER}/app`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    await page.screenshot({
      path: path.join(SHOTS, 'user__fixture__home-light__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
    records.push({
      app: 'user',
      mode: 'light',
      id: 'home',
      url: page.url(),
      width: 1280,
      screenshot: 'screenshots/user__fixture__home-light__1280.jpg',
      facts: await pageFacts(page),
      axe: await runAxe(page),
    });
    probes.push({ kind: 'user-light-theme', theme: (await pageFacts(page)).theme });
  });

  await withContext(browser, { width: 1280, mode: 'down', reducedMotion: 'reduce' }, async (page) => {
    await page.goto(`${PUBLIC}/`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    const motion = await page.evaluate(() => {
      const h1 = document.querySelector('h1');
      const cs = h1 ? getComputedStyle(h1) : null;
      return {
        reduced: window.matchMedia('(prefers-reduced-motion: reduce)').matches,
        animation: cs?.animationDuration ?? null,
        transition: cs?.transitionDuration ?? null,
        transform: cs?.transform ?? null,
      };
    });
    probes.push({ kind: 'reduced-motion-public-home', motion });
    await page.screenshot({
      path: path.join(SHOTS, 'public__down__home-reduced-motion__1280.jpg'),
      type: 'jpeg',
      quality: 55,
      fullPage: true,
    });
  });

  // PWA + offline against the user dev server (vite-plugin-pwa devOptions.enabled).
  await withContext(browser, { width: 1280, mode: 'down' }, async (page, context) => {
    const swEvents = [];
    page.on('console', (msg) => {
      if (/service worker|workbox|pwa/i.test(msg.text())) swEvents.push(msg.text().slice(0, 200));
    });
    await page.goto(`${USER}/app`, { waitUntil: 'domcontentloaded' });
    await settle(page, 'home');
    await page.waitForTimeout(1500);
    const pwa = await page.evaluate(async () => {
      const link = document.querySelector('link[rel="manifest"]');
      let manifest = null;
      let manifestStatus = null;
      if (link) {
        const res = await fetch(link.href);
        manifestStatus = res.status;
        manifest = await res.json().catch(() => null);
      }
      const regs = await navigator.serviceWorker?.getRegistrations?.().catch(() => []) ?? [];
      const iconChecks = [];
      if (manifest?.icons) {
        for (const icon of manifest.icons) {
          const href = new URL(icon.src, location.href).toString();
          const res = await fetch(href);
          iconChecks.push({ src: icon.src, sizes: icon.sizes, purpose: icon.purpose ?? null, status: res.status, type: res.headers.get('content-type') });
        }
      }
      return {
        title: document.title,
        manifestHref: link?.href ?? null,
        manifestStatus,
        manifest,
        swCount: regs.length,
        swScopes: regs.map((r) => r.scope),
        swScript: regs.map((r) => r.active?.scriptURL || r.installing?.scriptURL || r.waiting?.scriptURL || null),
        controller: navigator.serviceWorker?.controller?.scriptURL ?? null,
        iconChecks,
        displayMode: window.matchMedia('(display-mode: standalone)').matches,
      };
    });
    probes.push({ kind: 'pwa-dev', pwa, swEvents });

    await context.setOffline(true);
    let offlineResult = 'unknown';
    try {
      const res = await page.goto(`${USER}/app`, { waitUntil: 'domcontentloaded', timeout: 8000 });
      offlineResult = `status ${res?.status() ?? 'null'} url ${page.url()}`;
      await page.screenshot({
        path: path.join(SHOTS, 'user__down__offline-reload__1280.jpg'),
        type: 'jpeg',
        quality: 55,
        fullPage: true,
      });
    } catch (err) {
      offlineResult = String(err).slice(0, 300);
      try {
        await page.screenshot({
          path: path.join(SHOTS, 'user__down__offline-reload__1280.jpg'),
          type: 'jpeg',
          quality: 40,
          fullPage: false,
        });
      } catch {
        /* ignore */
      }
    }
    probes.push({ kind: 'offline-reload', offlineResult, onlineFlag: await page.evaluate(() => navigator.onLine).catch(() => null) });
    await context.setOffline(false);
    await page.goto(`${USER}/app/offline`, { waitUntil: 'domcontentloaded' }).catch(() => {});
    probes.push({
      kind: 'offline-route-while-online',
      url: page.url(),
      text: (await page.locator('body').innerText().catch(() => '')).slice(0, 400),
    });
  });

  } catch (err) {
    console.error('AUDIT_FATAL', err);
    probes.push({ kind: 'fatal', error: String(err).slice(0, 800) });
  }

  await browser.close();

  const axeByRoute = {};
  for (const rec of records) {
    if (!rec.axe) continue;
    const key = `${rec.app}|${rec.mode}|${rec.id}|${rec.width}`;
    axeByRoute[key] = {
      violations: rec.axe.violationCount,
      nodes: rec.axe.nodeCount,
      byImpact: rec.axe.byImpact,
      incomplete: rec.axe.incompleteCount,
      rules: rec.axe.rules.map((r) => r.id),
    };
  }

  const summary = {
    started,
    finished: new Date().toISOString(),
    environment: {
      public: PUBLIC,
      user: USER,
      admin: ADMIN,
      widths: WIDTHS,
      note: 'core-api was not running (no Docker). mode=down is the live proxy failure. mode=auth-only mocks only auth/session endpoints and returns 503 for data APIs. mode=fixture mocks contract-shaped sample payloads, including apps/user/src/data/mock.ts coordinates for the live point.',
    },
    counts: {
      captures: records.length,
      probes: probes.length,
      screenshots: records.filter((r) => r.screenshot).length,
    },
    axeByRoute,
  };

  await writeFile(path.join(OUT, 'summary.json'), JSON.stringify(summary, null, 2));
  await writeFile(path.join(OUT, 'captures.json'), JSON.stringify(records, null, 2));
  await writeFile(path.join(OUT, 'probes.json'), JSON.stringify(probes, null, 2));
  console.log(`wrote ${records.length} captures to ${OUT}`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
