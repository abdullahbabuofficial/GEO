import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";

test.use({ serviceWorkers: "block" });

const DEVICE_1 = "11111111-1111-4111-8111-111111111111";
const DEVICE_2 = "22222222-2222-4222-8222-222222222222";
const PLACE_1 = "33333333-3333-4333-8333-333333333333";
const TRIP_1 = "44444444-4444-4444-8444-444444444444";

function buildFixtures() {
  return {
    meSignedIn: {
      owner_id: "00000000-0000-4000-8000-000000000001",
      session_id: "sess-owner-e2e-01",
      display_name: "Owner",
      setup_completed: true,
      step_up_active: false,
      theme_preference: "dark",
      authenticated: true,
      settings: {
        alert_email: "owner@example.com",
        quiet_hours: false,
      },
    },
    meSetupRequired: {
      setup_required: true,
      setup_disabled: false,
      setup_completed: false,
      authenticated: false,
    },
    devices: [
      {
        id: DEVICE_1,
        owner_id: "00000000-0000-4000-8000-000000000001",
        label: "Primary Pixel 9 Pro",
        platform: "android",
        status: "active",
        last_seen_at: "2026-12-17T20:45:00.000Z",
        created_at: "2026-12-01T08:00:00.000Z",
        // Intentionally omit `caveats` to verify defensive rendering on TrustPage
        trust: {
          aggregate_score: 0.88,
          confidence: "high",
          signals: [
            {
              source: "device_gnss",
              label: "GNSS",
              summary: "Horizontal accuracy 6m",
              observed_at: "2026-12-17T20:45:00.000Z",
            },
            {
              source: "camara",
              label: "Simulated",
              summary: "Local CAMARA simulator match",
              observed_at: "2026-12-17T20:44:00.000Z",
            },
          ],
        },
      },
      {
        id: DEVICE_2,
        owner_id: "00000000-0000-4000-8000-000000000001",
        label: "Travel iPhone 16",
        platform: "ios",
        status: "active",
        last_seen_at: "2026-12-17T19:10:00.000Z",
        created_at: "2026-12-05T11:30:00.000Z",
      },
    ],
    liveLocations: {
      generated_at: "2026-12-17T20:46:00.000Z",
      points: [
        {
          device_id: DEVICE_1,
          recorded_at: "2026-12-17T20:45:40.000Z",
          received_at: "2026-12-17T20:45:42.000Z",
          latitude: 23.8103,
          longitude: 90.4125,
          accuracy_m: 6.4,
          speed_mps: 1.2,
          heading_deg: 45,
          stale: false,
          expires_at: new Date(Date.now() + 75_000).toISOString(),
        },
        {
          device_id: DEVICE_2,
          recorded_at: "2026-12-17T19:10:00.000Z",
          received_at: "2026-12-17T19:10:03.000Z",
          latitude: 23.7925,
          longitude: 90.4078,
          accuracy_m: 18.0,
          speed_mps: 0,
          stale: true,
          expires_at: "2026-12-17T19:11:30.000Z",
        },
      ],
    },
    geofences: [
      {
        id: PLACE_1,
        owner_id: "00000000-0000-4000-8000-000000000001",
        name: "Home Perimeter",
        description: "Primary residential geofence",
        geometry: {
          type: "Polygon",
          coordinates: [
            [
              [90.41, 23.808],
              [90.415, 23.808],
              [90.415, 23.813],
              [90.41, 23.813],
              [90.41, 23.808],
            ],
          ],
        },
        center: { latitude: 23.8105, longitude: 90.4125 },
        radius_m: 250,
        triggers: ["enter", "exit"],
        enabled: true,
        created_at: "2026-12-02T09:00:00.000Z",
        updated_at: "2026-12-15T12:00:00.000Z",
      },
    ],
    alerts: [
      {
        id: "55555555-5555-4555-8555-555555555551",
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: DEVICE_1,
        geofence_id: PLACE_1,
        kind: "geofence_enter",
        severity: "info",
        title: "Entered Home Perimeter",
        body: "Primary Pixel 9 Pro entered Home Perimeter.",
        created_at: "2026-12-17T20:30:00.000Z",
      },
      {
        id: "55555555-5555-4555-8555-555555555552",
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: DEVICE_2,
        kind: "trust_degraded",
        severity: "warning",
        title: "Advisory confidence reduced (Simulated)",
        body: "Live fix aged past 90s TTL without fresh carrier corroboration.",
        created_at: "2026-12-17T19:15:00.000Z",
      },
      {
        id: "55555555-5555-4555-8555-555555555553",
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: DEVICE_1,
        kind: "sim_swap",
        severity: "critical",
        title: "Carrier SIM swap advisory (Simulated)",
        body: "Simulated carrier webhook reported a recent SIM change.",
        created_at: "2026-12-17T18:50:00.000Z",
      },
    ],
    trips: [
      {
        id: TRIP_1,
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: DEVICE_1,
        status: "completed",
        started_at: "2026-12-17T17:00:00.000Z",
        ended_at: "2026-12-17T17:42:00.000Z",
        distance_m: 12480,
        point_count: 148,
        retention_until: "2026-12-24T17:42:00.000Z",
        created_at: "2026-12-17T17:00:00.000Z",
      },
    ],
    tripPoints: {
      trip_id: TRIP_1,
      points: [
        {
          time: "2026-12-17T17:00:00.000Z",
          trip_id: TRIP_1,
          device_id: DEVICE_1,
          latitude: 23.7925,
          longitude: 90.4078,
          accuracy_m: 7,
          speed_mps: 8.5,
          recorded_at: "2026-12-17T17:00:00.000Z",
          received_at: "2026-12-17T17:00:01.000Z",
        },
        {
          time: "2026-12-17T17:42:00.000Z",
          trip_id: TRIP_1,
          device_id: DEVICE_1,
          latitude: 23.8103,
          longitude: 90.4125,
          accuracy_m: 6,
          speed_mps: 0.4,
          recorded_at: "2026-12-17T17:42:00.000Z",
          received_at: "2026-12-17T17:42:01.000Z",
        },
      ],
    },
    consents: {
      consents: [
        { purpose: "live_tracking", granted: true, version: "1", granted_at: "2026-12-01T08:05:00.000Z" },
        { purpose: "trip_recording", granted: true, version: "1", granted_at: "2026-12-01T08:05:00.000Z" },
        { purpose: "camara_enrichment", granted: false, version: "1" },
        { purpose: "notifications", granted: true, version: "1", granted_at: "2026-12-02T10:00:00.000Z" },
        { purpose: "notifications_geofence", granted: true, version: "1", granted_at: "2026-12-02T10:00:00.000Z" },
      ],
    },
    credentials: {
      credentials: [
        {
          id: "cred-passkey-1",
          friendly_name: "YubiKey 5C NFC",
          created_at: "2026-12-01T08:00:00.000Z",
        },
      ],
    },
    sessions: {
      sessions: [
        {
          id: "sess-owner-e2e-01",
          current: true,
          created_at: "2026-12-17T18:00:00.000Z",
          expires_at: "2026-12-18T18:00:00.000Z",
        },
        {
          id: "sess-owner-e2e-02",
          current: false,
          created_at: "2026-12-16T11:20:00.000Z",
          expires_at: "2026-12-18T11:20:00.000Z",
        },
      ],
    },
  };
}

async function stubFullApi(
  page: Page,
  options: {
    setupRequired?: boolean;
    unauthenticated?: boolean;
    fixtures?: ReturnType<typeof buildFixtures>;
  } = {},
) {
  const fx = options.fixtures ?? buildFixtures();
  await page.route("**/api/**", async (route) => {
    const url = new URL(route.request().url());
    const p = url.pathname;
    const respond = (body: unknown, status = 200) =>
      route.fulfill({
        status,
        contentType: "application/json",
        body: JSON.stringify(body),
      });

    if (p.includes("/api/v1/auth/me")) {
      if (options.setupRequired) return respond(fx.meSetupRequired);
      if (options.unauthenticated) {
        return respond({
          setup_required: false,
          setup_disabled: true,
          setup_completed: true,
          authenticated: false,
        });
      }
      return respond(fx.meSignedIn);
    }
    if (p.includes("/api/v1/auth/credentials")) return respond(fx.credentials);
    if (p === "/api/v1/sessions") return respond(fx.sessions);
    if (p === "/api/v1/devices") return respond({ devices: fx.devices });
    if (p.startsWith("/api/v1/devices/")) {
      const id = p.split("/").pop();
      const found = fx.devices.find((d) => d.id === id) ?? fx.devices[0];
      return respond(found);
    }
    if (p.includes("/api/v1/locations/live")) return respond(fx.liveLocations);
    if (p === "/api/v1/geofences") return respond({ geofences: fx.geofences });
    if (p.startsWith("/api/v1/geofences/")) {
      const id = p.split("/").pop();
      const found = fx.geofences.find((g) => g.id === id) ?? fx.geofences[0];
      return respond(found);
    }
    if (p.includes("/api/v1/alerts")) return respond({ alerts: fx.alerts });
    if (p === "/api/v1/trips") return respond({ trips: fx.trips });
    if (p.endsWith("/points")) return respond(fx.tripPoints);
    if (p.startsWith("/api/v1/trips/")) return respond(fx.trips[0]);
    if (p.includes("/api/v1/consents")) return respond(fx.consents);
    return respond({});
  });
}

async function setThemeBeforeLoad(page: Page, theme: "dark" | "light") {
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: theme });
  await page.addInitScript((mode) => {
    localStorage.setItem("geo-theme", mode);
  }, theme);
}

async function assertScreenClean(page: Page, expectedHeading: string, theme: "dark" | "light") {
  await page.waitForFunction(
    (mode) => document.documentElement.dataset.theme === mode,
    theme,
  );
  await expect(page.locator("main#main-content")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveText(expectedHeading);
  await expect(page.locator('a[href="#main-content"]')).toHaveCount(1);

  const metrics = await page.evaluate(() => {
    const vw = window.innerWidth;
    const docOverflow = Math.round(document.documentElement.scrollWidth - vw);

    const smallTargets: Array<{ tag: string; text: string; w: number; h: number }> = [];
    for (const el of document.querySelectorAll(
      'a, button, input, select, textarea, [role="switch"]',
    )) {
      const style = getComputedStyle(el);
      if (style.display === "none" || style.visibility === "hidden" || style.opacity === "0") {
        continue;
      }
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      if (el.className && String(el.className).includes("sr-only")) continue;
      if (el.closest(".maplibregl-ctrl")) continue;
      if (rect.height < 43.5 || rect.width < 43.5) {
        smallTargets.push({
          tag: el.tagName.toLowerCase(),
          text: (
            el.textContent ||
            el.getAttribute("aria-label") ||
            el.getAttribute("placeholder") ||
            ""
          )
            .trim()
            .slice(0, 40),
          w: Math.round(rect.width),
          h: Math.round(rect.height),
        });
      }
    }

    const clippedTables: Array<{ tableW: number; wrapW: number }> = [];
    for (const tbl of document.querySelectorAll("table")) {
      const rect = tbl.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const parent = tbl.parentElement;
      const wrapW = parent ? parent.getBoundingClientRect().width : rect.width;
      if (tbl.scrollWidth > wrapW + 2) {
        clippedTables.push({ tableW: Math.round(tbl.scrollWidth), wrapW: Math.round(wrapW) });
      }
    }

    return { vw, docOverflow, smallTargets, clippedTables };
  });

  expect(metrics.docOverflow, `horizontal overflow at ${metrics.vw}px`).toBeLessThanOrEqual(1);
  expect(metrics.clippedTables, `clipped tables at ${metrics.vw}px`).toEqual([]);
  expect(
    metrics.smallTargets,
    `touch targets < 44px on ${page.url()} (${theme}, ${metrics.vw}px)`,
  ).toEqual([]);

  const axe = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
    .analyze();
  expect(
    axe.violations,
    `WCAG 2.2 AA violations on ${page.url()} (${theme}, ${metrics.vw}px):\n${JSON.stringify(axe.violations, null, 2)}`,
  ).toEqual([]);
}

const PUBLIC_SCREENS = [
  { path: "/", heading: "Private location intelligence" },
  { path: "/setup", heading: "Owner setup", setupRequired: true },
  { path: "/login", heading: "Passkey sign-in" },
  { path: "/recovery", heading: "Recovery" },
  { path: "/auth/callback?reason=expired", heading: "Auth callback", unauthenticated: true },
  { path: "/offline", heading: "Offline" },
] as const;

const USER_SCREEN_GROUPS = [
  {
    group: "core workspace (home, map, devices, detail, enroll, places)",
    routes: [
      { path: "/app/", heading: "Home" },
      { path: "/app/map", heading: "Live map" },
      { path: "/app/devices", heading: "Devices" },
      { path: `/app/devices/${DEVICE_1}`, heading: "Primary Pixel 9 Pro" },
      { path: "/app/enroll", heading: "Enroll device" },
      { path: "/app/places", heading: "Places" },
    ],
  },
  {
    group: "geofences, alerts, trust & trips",
    routes: [
      { path: "/app/places/new", heading: "New place" },
      { path: `/app/places/${PLACE_1}`, heading: "Home Perimeter" },
      { path: "/app/alerts", heading: "Alerts" },
      { path: "/app/trust", heading: "Location trust" },
      { path: "/app/trips", heading: "Trips" },
      { path: `/app/trips/${TRIP_1}`, heading: "Trip playback" },
    ],
  },
  {
    group: "account, preferences, security, more & offline",
    routes: [
      { path: "/app/notifications", heading: "Notifications" },
      { path: "/app/settings", heading: "Settings" },
      { path: "/app/privacy", heading: "Privacy" },
      { path: "/app/security", heading: "Security" },
      { path: "/app/more", heading: "More" },
      { path: "/app/offline", heading: "You're offline" },
    ],
  },
] as const;

test.describe("Public app (all 6 screens) visual, responsive & WCAG 2.2 AA audit", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("all 6 Public screens pass layout, touch targets, WCAG 2.2 AA (dark & light) & live theme switcher", async ({
    page,
  }) => {
    test.setTimeout(60_000);
    const pageErrors: string[] = [];
    page.on("pageerror", (err) => pageErrors.push(err.message));

    for (const theme of ["dark", "light"] as const) {
      await setThemeBeforeLoad(page, theme);
      for (const screen of PUBLIC_SCREENS) {
        await page.unroute("**/api/**");
        await stubFullApi(page, {
          setupRequired: "setupRequired" in screen ? screen.setupRequired : false,
          unauthenticated: "unauthenticated" in screen ? screen.unauthenticated : false,
        });
        await page.goto(`${PUBLIC_BASE}${screen.path}`, { waitUntil: "networkidle" });
        await assertScreenClean(page, screen.heading, theme);
      }
    }

    // Live theme dropdown switches theme on / without disrupting SkipLink Tab stop #1
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${PUBLIC_BASE}/`, { waitUntil: "networkidle" });
    await page.getByRole("button", { name: /^Theme:/i }).click();
    await page.getByRole("menuitem", { name: /light/i }).click();
    await expect
      .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
      .toBe("light");

    expect(pageErrors, "uncaught page errors").toEqual([]);
  });
});

test.describe("User PWA (all 18 screens) visual, responsive & WCAG 2.2 AA audit", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  for (const batch of USER_SCREEN_GROUPS) {
    test(`${batch.group} pass layout, touch targets & WCAG 2.2 AA in dark and light themes`, async ({
      page,
    }) => {
      test.setTimeout(60_000);
      const pageErrors: string[] = [];
      page.on("pageerror", (err) => pageErrors.push(err.message));

      await stubFullApi(page);

      for (const theme of ["dark", "light"] as const) {
        await setThemeBeforeLoad(page, theme);
        for (const screen of batch.routes) {
          await page.goto(`${USER_BASE}${screen.path}`, { waitUntil: "networkidle" });
          await assertScreenClean(page, screen.heading, theme);
        }
      }

      expect(pageErrors, "uncaught page errors").toEqual([]);
    });
  }
});

test.describe("User PWA narrow phone (320px) & tablet (768px) responsiveness sweep", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("dense User screens render with zero overflow, >=44px targets & zero axe violations at 320px (mobile) and 768px (tablet)", async ({
    page,
  }) => {
    const initialWidth = page.viewportSize()?.width ?? 1280;
    const targetViewport =
      initialWidth < 1024 ? { width: 320, height: 568 } : { width: 768, height: 1024 };

    const pageErrors: string[] = [];
    page.on("pageerror", (err) => pageErrors.push(err.message));

    await stubFullApi(page);
    await setThemeBeforeLoad(page, "dark");
    await page.setViewportSize(targetViewport);

    const keyRoutes = [
      { path: "/app/", heading: "Home" },
      { path: "/app/map", heading: "Live map" },
      { path: "/app/trust", heading: "Location trust" },
      { path: "/app/alerts", heading: "Alerts" },
      { path: "/app/settings", heading: "Settings" },
      { path: "/app/security", heading: "Security" },
      { path: "/app/places/new", heading: "New place" },
      { path: `/app/trips/${TRIP_1}`, heading: "Trip playback" },
    ] as const;

    for (const screen of keyRoutes) {
      await page.goto(`${USER_BASE}${screen.path}`, { waitUntil: "networkidle" });
      await assertScreenClean(page, screen.heading, "dark");
    }

    expect(pageErrors, "uncaught page errors").toEqual([]);
  });
});

test.describe("User PWA interactive E2E owner journeys", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("Journey 1: /app/ active Home highlight, KPI navigation, secondary route nav highlight & Alerts in More hub", async ({
    page,
  }) => {
    await stubFullApi(page);
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${USER_BASE}/app/`, { waitUntil: "networkidle" });

    // Home link must be active on trailing-slash /app/ with real alpha highlight
    const nav = page.getByRole("navigation", { name: "Primary" });
    const homeLink = nav.getByRole("link", { name: /Home/i });
    await expect(homeLink).toHaveAttribute("aria-current", "page");
    const homeBg = await homeLink.evaluate((el) => getComputedStyle(el).backgroundColor);
    expect(homeBg).not.toBe("rgba(0, 0, 0, 0)");
    expect(homeBg).not.toBe("transparent");

    // Click Open alerts KPI tile to navigate to /app/alerts
    await page.getByRole("link", { name: /Open alerts/i }).click();
    await expect(page).toHaveURL(/\/app\/alerts$/);

    // On mobile (< 1024px) More tab highlights; on desktop (>= 1024px) Alerts sidebar item highlights
    const vw = page.viewportSize()?.width ?? 1280;
    if (vw < 1024) {
      await expect(nav.getByRole("link", { name: /More/i })).toHaveAttribute(
        "aria-current",
        "page",
      );
    } else {
      await expect(nav.getByRole("link", { name: /^Alerts$/i })).toHaveAttribute(
        "aria-current",
        "page",
      );
    }

    // More hub exposes Alerts link cleanly
    await page.goto(`${USER_BASE}/app/more`, { waitUntil: "networkidle" });
    await expect(
      page.locator("main").getByRole("link", { name: /Alerts/i }),
    ).toBeVisible();
  });

  test("Journey 2: TrustPage handles omitted caveats without crashing and distinguishes Simulated evidence", async ({
    page,
  }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (err) => pageErrors.push(err.message));

    await stubFullApi(page);
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${USER_BASE}/app/trust`, { waitUntil: "networkidle" });

    await expect(page.getByRole("heading", { level: 1, name: "Location trust" })).toBeVisible();
    await expect(page.getByText("Simulated", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("88").first()).toBeVisible();

    // Device heading links to device detail
    await page.getByRole("link", { name: /Primary Pixel 9 Pro/i }).click();
    await expect(page).toHaveURL(new RegExp(`/app/devices/${DEVICE_1}$`));
    expect(pageErrors).toEqual([]);
  });

  test("Journey 3: AlertsPage status filter pills, empty filter recovery & Acknowledge flow", async ({
    page,
  }) => {
    const fx = buildFixtures();
    const alerts = fx.alerts.map((a) => ({ ...a }));
    let ackedId: string | null = null;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      const respond = (body: unknown) =>
        route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

      if (url.pathname.includes("/api/v1/auth/me")) return respond(fx.meSignedIn);
      if (url.pathname === "/api/v1/alerts") return respond({ alerts });
      if (url.pathname.endsWith("/ack") && req.method() === "POST") {
        const parts = url.pathname.split("/");
        const id = parts[parts.length - 2];
        ackedId = id;
        const target = alerts.find((a) => a.id === id);
        if (target) {
          (target as { acked_at?: string }).acked_at = new Date().toISOString();
        }
        return respond({ ok: true });
      }
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${USER_BASE}/app/alerts`, { waitUntil: "networkidle" });

    // Acknowledged (0) shows empty filter recovery with >= 44px CTA
    await page.getByRole("button", { name: /Acknowledged \(0\)/i }).click();
    const resetBtn = page.getByRole("button", { name: "Show all alerts" });
    await expect(resetBtn).toBeVisible();
    const box = await resetBtn.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    await resetBtn.click();

    // Acknowledge first open alert
    await page.getByRole("button", { name: "Acknowledge", exact: true }).first().click();
    await expect.poll(() => ackedId).toBe(alerts[0].id);
    await expect(page.getByRole("button", { name: /Acknowledged \(1\)/i })).toBeVisible();
  });

  test("Journey 4: Destructive confirmation Dialogs protect Device revoke, Place delete, Trip delete & Session revoke", async ({
    page,
  }) => {
    const fx = buildFixtures();
    let deviceRevokes = 0;
    let placeDeletes = 0;
    let tripDeletes = 0;
    let sessionRevokes = 0;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      const p = url.pathname;
      const m = req.method();
      const respond = (body: unknown) =>
        route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

      if (p.includes("/api/v1/auth/me")) return respond(fx.meSignedIn);
      if (p.includes("/api/v1/auth/credentials")) return respond(fx.credentials);
      if (p === "/api/v1/sessions" && m === "GET") return respond(fx.sessions);
      if (p.startsWith("/api/v1/sessions/") && m === "DELETE") {
        sessionRevokes += 1;
        return respond({ status: "revoked" });
      }
      if (p === "/api/v1/devices") return respond({ devices: fx.devices });
      if (p === `/api/v1/devices/${DEVICE_1}` && m === "GET") return respond(fx.devices[0]);
      if (p.includes(`/api/v1/devices/${DEVICE_1}`) && (m === "DELETE" || m === "POST")) {
        deviceRevokes += 1;
        return respond({ status: "revoked" });
      }
      if (p.includes("/api/v1/locations/live")) return respond(fx.liveLocations);
      if (p === "/api/v1/geofences") return respond({ geofences: fx.geofences });
      if (p === `/api/v1/geofences/${PLACE_1}` && m === "GET") return respond(fx.geofences[0]);
      if (p === `/api/v1/geofences/${PLACE_1}` && m === "DELETE") {
        placeDeletes += 1;
        return respond({ deleted: true });
      }
      if (p === "/api/v1/trips") return respond({ trips: fx.trips });
      if (p.endsWith("/points")) return respond(fx.tripPoints);
      if (p === `/api/v1/trips/${TRIP_1}` && m === "GET") return respond(fx.trips[0]);
      if (p === `/api/v1/trips/${TRIP_1}` && m === "DELETE") {
        tripDeletes += 1;
        return respond({ deleted: true });
      }
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");

    // 1. DeviceDetailPage revoke confirmation + focus restoration
    await page.goto(`${USER_BASE}/app/devices/${DEVICE_1}`, { waitUntil: "networkidle" });
    const revokeDeviceBtn = page.getByRole("button", { name: "Revoke device" });
    await revokeDeviceBtn.click();
    let dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: "Revoke device?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
    await expect(revokeDeviceBtn).toBeFocused();
    expect(deviceRevokes).toBe(0);
    await revokeDeviceBtn.click();
    await dialog.getByRole("button", { name: "Confirm revoke" }).click();
    await expect.poll(() => deviceRevokes).toBe(1);

    // 2. PlaceDetailPage delete confirmation + focus restoration
    await page.goto(`${USER_BASE}/app/places/${PLACE_1}`, { waitUntil: "networkidle" });
    const deletePlaceBtn = page.getByRole("button", { name: "Delete place" });
    await deletePlaceBtn.click();
    dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: "Delete place?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(deletePlaceBtn).toBeFocused();
    expect(placeDeletes).toBe(0);
    await deletePlaceBtn.click();
    await dialog.getByRole("button", { name: "Confirm delete" }).click();
    await expect.poll(() => placeDeletes).toBe(1);
    await expect(page).toHaveURL(/\/app\/places$/);

    // 3. TripDetailPage delete confirmation + focus restoration
    await page.goto(`${USER_BASE}/app/trips/${TRIP_1}`, { waitUntil: "networkidle" });
    await expect(page.getByRole("link", { name: "Back to trips" })).toBeVisible();
    const deleteTripBtn = page.getByRole("button", { name: "Delete trip" });
    await deleteTripBtn.click();
    dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: "Delete recorded trip?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(deleteTripBtn).toBeFocused();
    expect(tripDeletes).toBe(0);
    await deleteTripBtn.click();
    await dialog.getByRole("button", { name: "Confirm delete" }).click();
    await expect.poll(() => tripDeletes).toBe(1);
    await expect(page).toHaveURL(/\/app\/trips$/);

    // 4. SecurityPage single Sign out + Current badge + session revoke confirmation + focus restoration
    await page.goto(`${USER_BASE}/app/security`, { waitUntil: "networkidle" });
    await expect(page.getByText("YubiKey 5C NFC")).toBeVisible();
    await expect(page.getByText("Current", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Sign out" })).toHaveCount(1);
    const revokeSessionBtn = page.getByRole("button", { name: "Revoke" });
    await revokeSessionBtn.click();
    dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: "Revoke session?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(revokeSessionBtn).toBeFocused();
    expect(sessionRevokes).toBe(0);
    await revokeSessionBtn.click();
    await dialog.getByRole("button", { name: "Confirm revoke" }).click();
    await expect.poll(() => sessionRevokes).toBe(1);
  });

  test("Journey 5: SettingsPage applies saved theme live and populated DevicesPage exposes Enroll device CTA", async ({
    page,
  }) => {
    const fx = buildFixtures();
    let profileUpdates = 0;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      const respond = (body: unknown) =>
        route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

      if (url.pathname.includes("/api/v1/auth/me") && req.method() === "GET") {
        return respond(fx.meSignedIn);
      }
      if (url.pathname.includes("/api/v1/auth/") && (req.method() === "PATCH" || req.method() === "PUT")) {
        profileUpdates += 1;
        fx.meSignedIn.theme_preference = "light";
        return respond(fx.meSignedIn);
      }
      if (url.pathname === "/api/v1/devices") return respond({ devices: fx.devices });
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${USER_BASE}/app/settings`, { waitUntil: "networkidle" });

    // Switch theme to light and save -> live theme updates immediately
    await page.getByRole("combobox", { name: /Theme/i }).selectOption("light");
    await page.getByRole("button", { name: "Save" }).click();
    await expect.poll(() => profileUpdates).toBe(1);
    await expect
      .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
      .toBe("light");

    // Populated DevicesPage offers Enroll device header CTA -> navigates to /app/enroll
    await page.goto(`${USER_BASE}/app/devices`, { waitUntil: "networkidle" });
    const enrollLink = page.getByRole("link", { name: "Enroll device" });
    await expect(enrollLink).toBeVisible();
    const box = await enrollLink.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    await enrollLink.click();
    await expect(page).toHaveURL(/\/app\/enroll$/);
  });
});
