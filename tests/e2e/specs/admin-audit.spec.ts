import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const ADMIN_BASE = process.env.GEO_ADMIN_URL ?? "http://127.0.0.1:5175";

test.use({ serviceWorkers: "block" });

const ADMIN_ROUTES = [
  { name: "step-up", path: "/admin/step-up", heading: "Admin verification", locked: true },
  { name: "overview", path: "/admin/", heading: "Overview" },
  { name: "health", path: "/admin/health", heading: "Health" },
  { name: "carriers", path: "/admin/carriers", heading: "Carriers" },
  { name: "subscriptions", path: "/admin/subscriptions", heading: "Subscriptions" },
  { name: "events", path: "/admin/events", heading: "Events" },
  { name: "metrics", path: "/admin/metrics", heading: "Metrics" },
  { name: "audit", path: "/admin/audit", heading: "Audit" },
  { name: "backups", path: "/admin/backups", heading: "Backups" },
  { name: "config", path: "/admin/config", heading: "Config" },
] as const;

function buildAdminFixtures() {
  return {
    meUnlocked: {
      owner_id: "00000000-0000-4000-8000-000000000001",
      session_id: "sess-admin-audit-01",
      display_name: "Owner",
      setup_completed: true,
      step_up_active: true,
      step_up_expires_at: new Date(Date.now() + 12 * 60_000).toISOString(),
      theme_preference: "dark",
      authenticated: true,
    },
    meLocked: {
      owner_id: "00000000-0000-4000-8000-000000000001",
      session_id: "sess-admin-audit-01",
      display_name: "Owner",
      setup_completed: true,
      step_up_active: false,
      theme_preference: "dark",
      authenticated: true,
    },
    health: {
      status: "degraded",
      checked_at: "2026-12-15T18:10:00.000Z",
      version: "0.1.0",
      components: [
        {
          name: "postgres",
          status: "ok",
          latency_ms: 4,
          checked_at: "2026-12-15T18:10:00.000Z",
          detail: "PostGIS 16 RLS active",
        },
        {
          name: "redis",
          status: "ok",
          latency_ms: 2,
          checked_at: "2026-12-15T18:10:00.000Z",
          detail: "Volatile live TTL <= 90s",
        },
        {
          name: "camara-bridge",
          status: "degraded",
          latency_ms: 184,
          checked_at: "2026-12-15T18:10:00.000Z",
          detail: "Elevated latency to carrier simulator webhook queue",
        },
        {
          name: "camara-upstream",
          status: "ok",
          latency_ms: 42,
          checked_at: "2026-12-15T18:10:00.000Z",
          simulated: true,
          detail: "Local CAMARA simulator probe",
        },
      ],
    },
    carriers: {
      mode: "simulator",
      upstream_status: "ok",
      simulated: true,
      checked_at: "2026-12-15T18:10:00.000Z",
      label_policy:
        "Simulated vs Provider labeling is mandatory across all evidence, trust, and operational screens.",
    },
    devices: {
      devices: [
        {
          id: "11111111-1111-4111-8111-111111111111",
          label: "Primary Pixel 9 Pro",
          platform: "android",
          status: "active",
        },
        {
          id: "22222222-2222-4222-8222-222222222222",
          label: "Travel iPhone 16",
          platform: "ios",
          status: "active",
        },
      ],
    },
    subscriptions: [
      {
        id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1",
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: "11111111-1111-4111-8111-111111111111",
        provider: "simulator",
        external_id: "sim-sub-0001",
        event_type: "org.camaraproject.geofencing.v0.area-entered",
        status: "active",
        callback_url: "https://camara-bridge.internal.example/webhooks/camara",
        simulated: true,
        mode: "simulator",
        created_at: "2026-12-15T17:20:00.000Z",
        updated_at: "2026-12-15T17:20:00.000Z",
      },
      {
        id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2",
        owner_id: "00000000-0000-4000-8000-000000000001",
        device_id: "",
        provider: "simulator",
        external_id: "",
        event_type: "org.camaraproject.sim-swap.v0.swapped",
        status: "pending",
        callback_url: "",
        simulated: true,
        mode: "simulator",
        created_at: "2026-12-15T17:45:00.000Z",
        updated_at: "2026-12-15T17:45:00.000Z",
      },
    ],
    events: {
      events: [
        {
          id: "evt-row-1",
          event_id: "ce-geofence-enter-0001",
          provider: "simulator",
          event_type: "org.camaraproject.geofencing.v0.area-entered",
          device_id: "11111111-1111-4111-8111-111111111111",
          simulated: true,
          accepted: true,
          reason: "",
          observed_at: "2026-12-15T18:05:12.000Z",
          created_at: "2026-12-15T18:05:13.000Z",
        },
        {
          id: "evt-row-2",
          event_id: "ce-sim-swap-check-0002",
          provider: "simulator",
          event_type: "org.camaraproject.sim-swap.v0.swapped",
          device_id: "redacted",
          simulated: true,
          accepted: false,
          reason: "consent_denied",
          observed_at: "2026-12-15T17:58:40.000Z",
          created_at: "2026-12-15T17:58:40.000Z",
        },
        {
          id: "evt-row-3",
          event_id: "ce-loc-verify-0003",
          provider: "simulator",
          event_type: "org.camaraproject.location-verification.v1.verified",
          device_id: "22222222-2222-4222-8222-222222222222",
          simulated: true,
          accepted: false,
          reason: "signature_invalid",
          observed_at: "2026-12-15T17:41:09.000Z",
          created_at: "2026-12-15T17:41:10.000Z",
        },
      ],
    },
    metrics: {
      window_start: "2026-12-15T17:10:00.000Z",
      window_end: "2026-12-15T18:10:00.000Z",
      ingest_points_per_sec: 14.28,
      live_ws_clients: 2,
      live_devices_active: 2,
      enrolled_devices_total: 2,
      active_trips_total: 1,
      alert_rate_per_hour: 3.5,
      webhook_events_accepted: 18,
      webhook_failures: 2,
      uptime_seconds: 194820,
    },
    audit: {
      chain_status: "verified",
      events: [
        {
          id: 1042,
          action: "admin.subscription_created",
          actor: "owner",
          resource_type: "camara_subscription",
          resource_id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1",
          created_at: "2026-12-15T17:45:00.000Z",
          hash: "audit-chain-hash-row-1042-sample",
          prev_hash: "audit-chain-hash-row-1041-sample",
        },
        {
          id: 1041,
          action: "auth.step_up_verified",
          actor: "owner",
          resource_type: "session",
          resource_id: "sess-admin-audit-01",
          created_at: "2026-12-15T17:42:10.000Z",
          hash: "audit-chain-hash-row-1041-sample",
          prev_hash: "",
        },
      ],
      next_cursor: "1040",
    },
    backups: {
      backup_dir_configured: true,
      readable: true,
      retention_days: 7,
      backups: [
        {
          name: "geo-sentinel-2026-12-15T03-15Z.dump.age",
          size_bytes: 18432910,
          modified_at: "2026-12-15T03:15:44.000Z",
        },
        {
          name: "geo-sentinel-2026-12-14T03-15Z.dump.age",
          size_bytes: 17910422,
          modified_at: "2026-12-14T03:15:38.000Z",
        },
      ],
    },
    config: {
      live_location_ttl_seconds: 90,
      trip_retention_days: 7,
      audit_retention_days: 90,
      backup_retention_days: 7,
      camara_mode: "simulator",
      field_encryption_configured: false,
      field_encryption_active: false,
      secrets_configured: {
        CAMARA_WEBHOOK_SECRET: true,
        GEO_OWNER_BOOTSTRAP_TOKEN: false,
      },
    },
  };
}

async function stubAdminApi(
  page: Page,
  options: {
    locked?: boolean;
    fixtures?: ReturnType<typeof buildAdminFixtures>;
  } = {},
) {
  const fx = options.fixtures ?? buildAdminFixtures();
  await page.route("**/api/**", async (route) => {
    const url = route.request().url();
    const respond = (body: unknown, status = 200) =>
      route.fulfill({
        status,
        contentType: "application/json",
        body: JSON.stringify(body),
      });
    if (url.includes("/api/v1/auth/me")) {
      return respond(options.locked ? fx.meLocked : fx.meUnlocked);
    }
    if (url.includes("/api/v1/admin/health")) return respond(fx.health);
    if (url.includes("/api/v1/admin/carriers")) return respond(fx.carriers);
    if (url.includes("/api/v1/admin/subscriptions")) {
      return respond({ subscriptions: fx.subscriptions });
    }
    if (url.includes("/api/v1/admin/events")) return respond(fx.events);
    if (url.includes("/api/v1/admin/metrics")) return respond(fx.metrics);
    if (url.includes("/api/v1/admin/audit")) return respond(fx.audit);
    if (url.includes("/api/v1/admin/backups")) return respond(fx.backups);
    if (url.includes("/api/v1/admin/config")) return respond(fx.config);
    if (url.includes("/api/v1/devices")) return respond(fx.devices);
    return respond({});
  });
}

async function setThemeBeforeLoad(page: Page, theme: "dark" | "light") {
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: theme });
  await page.addInitScript((mode) => {
    localStorage.setItem("geo-theme", mode);
  }, theme);
}

async function assertScreenLayoutAndA11y(page: Page, expectedHeading: string, theme: "dark" | "light") {
  await page.waitForFunction(
    (mode) => document.documentElement.dataset.theme === mode,
    theme,
  );
  await expect(page.locator("main#main-content")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveText(expectedHeading);

  const metrics = await page.evaluate(() => {
    const vw = window.innerWidth;
    const docOverflow = Math.round(document.documentElement.scrollWidth - vw);

    // Measure the shell/page header (top bar on mobile)
    const shellHeader = document.querySelector("header");
    const headerHeight = shellHeader ? Math.round(shellHeader.getBoundingClientRect().height) : 0;

    // Visible interactive targets must satisfy WCAG 2.5.8 / GEO >= 44px rule
    const smallTargets: Array<{ tag: string; text: string; w: number; h: number }> = [];
    for (const el of document.querySelectorAll("a, button, input, select, textarea")) {
      const style = getComputedStyle(el);
      if (style.display === "none" || style.visibility === "hidden" || style.opacity === "0") {
        continue;
      }
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      if (el.className && String(el.className).includes("sr-only")) continue;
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

    // Visible tables must not be clipped horizontally on mobile/tablet
    const clippedTables: Array<{ tableW: number; wrapW: number; hiddenPx: number }> = [];
    for (const tbl of document.querySelectorAll("table")) {
      const rect = tbl.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const parent = tbl.parentElement;
      const wrapW = parent ? parent.getBoundingClientRect().width : rect.width;
      if (tbl.scrollWidth > wrapW + 2) {
        clippedTables.push({
          tableW: Math.round(tbl.scrollWidth),
          wrapW: Math.round(wrapW),
          hiddenPx: Math.round(tbl.scrollWidth - wrapW),
        });
      }
    }

    // Desktop scroll wrappers around visible tables must be keyboard-focusable
    const unfocusableTableRegions: string[] = [];
    for (const tbl of document.querySelectorAll("table")) {
      const rect = tbl.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) continue;
      const parent = tbl.parentElement;
      if (parent && (parent.tabIndex < 0 || !parent.getAttribute("aria-label"))) {
        unfocusableTableRegions.push(parent.className);
      }
    }

    return {
      vw,
      docOverflow,
      headerHeight,
      smallTargets,
      clippedTables,
      unfocusableTableRegions,
    };
  });

  expect(metrics.docOverflow, `horizontal overflow at ${metrics.vw}px`).toBeLessThanOrEqual(1);
  if (metrics.vw < 1024) {
    expect(metrics.headerHeight, `mobile header height at ${metrics.vw}px`).toBeLessThanOrEqual(80);
    expect(metrics.clippedTables, `mobile clipped tables at ${metrics.vw}px`).toEqual([]);
  } else {
    expect(metrics.unfocusableTableRegions, "desktop table regions must be keyboard-focusable").toEqual([]);
  }
  expect(metrics.smallTargets, `touch targets < 44px at ${metrics.vw}px (${theme})`).toEqual([]);

  const axe = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
    .analyze();
  expect(
    axe.violations,
    `WCAG 2.2 AA violations on ${page.url()} (${theme}, ${metrics.vw}px):\n${JSON.stringify(axe.violations, null, 2)}`,
  ).toEqual([]);
}

test.describe("Admin E2E visual, responsive & WCAG 2.2 AA audit (all 10 screens)", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  for (const routeDef of ADMIN_ROUTES) {
    test(`${routeDef.name} (${routeDef.path}) passes layout, touch targets & WCAG 2.2 AA in dark and light themes`, async ({
      page,
    }) => {
      const pageErrors: string[] = [];
      const consoleErrors: string[] = [];
      page.on("pageerror", (err) => pageErrors.push(err.message));
      page.on("console", (msg) => {
        if (msg.type() === "error") consoleErrors.push(msg.text());
      });

      await stubAdminApi(page, { locked: "locked" in routeDef ? routeDef.locked : false });

      for (const theme of ["dark", "light"] as const) {
        await setThemeBeforeLoad(page, theme);
        await page.goto(`${ADMIN_BASE}${routeDef.path}`, { waitUntil: "networkidle" });
        await assertScreenLayoutAndA11y(page, routeDef.heading, theme);
      }

      expect(pageErrors, "uncaught page errors").toEqual([]);
      expect(consoleErrors, "console.error messages").toEqual([]);
    });
  }
});

test.describe("Admin narrow phone (320px) & tablet (768px) responsiveness audit", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("dense Admin screens render card layouts with zero overflow & zero axe violations at 320px (mobile) and 768px (tablet)", async ({
    page,
  }) => {
    const initialWidth = page.viewportSize()?.width ?? 1280;
    const targetViewport =
      initialWidth < 1024 ? { width: 320, height: 568 } : { width: 768, height: 1024 };

    await stubAdminApi(page);
    await setThemeBeforeLoad(page, "dark");

    const denseRoutes = [
      { path: "/admin/", heading: "Overview", hasCardList: false },
      { path: "/admin/subscriptions", heading: "Subscriptions", hasCardList: true },
      { path: "/admin/events", heading: "Events", hasCardList: true },
      { path: "/admin/audit", heading: "Audit", hasCardList: true },
      { path: "/admin/backups", heading: "Backups", hasCardList: true },
      { path: "/admin/config", heading: "Config", hasCardList: false },
    ] as const;

    await page.setViewportSize(targetViewport);
    for (const routeDef of denseRoutes) {
      await page.goto(`${ADMIN_BASE}${routeDef.path}`, { waitUntil: "networkidle" });
      await assertScreenLayoutAndA11y(page, routeDef.heading, "dark");

      if (routeDef.hasCardList) {
        await expect(page.locator("ul[aria-label]").first()).toBeVisible();
        await expect(page.locator("table").first()).toBeHidden();
      }
    }
  });
});

test.describe("Admin interactive E2E user journeys", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("Journey 1: /admin/ active nav highlight, live theme switching, mobile Sheet drawer & Overview KPI links", async ({
    page,
  }) => {
    await stubAdminApi(page);
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/`, { waitUntil: "networkidle" });

    const vw = page.viewportSize()?.width ?? 1280;

    if (vw >= 1024) {
      // Desktop sidebar: Overview active state must match /admin/ (trailing slash) and have real alpha background
      const overviewLink = page.getByRole("navigation", { name: "Admin" }).getByRole("link", {
        name: "Overview",
      });
      await expect(overviewLink).toHaveAttribute("aria-current", "page");
      const bgColor = await overviewLink.evaluate((el) => getComputedStyle(el).backgroundColor);
      expect(bgColor).not.toBe("rgba(0, 0, 0, 0)");
      expect(bgColor).not.toBe("transparent");

      await expect(page.locator("aside").getByText(/Step-up active/i)).toBeVisible();
      await expect(page.locator("aside").getByRole("link", { name: /Owner app/i })).toBeVisible();

      // Switch theme via desktop Theme dropdown
      await page.locator("aside").getByRole("button", { name: /Theme:/i }).click();
      await page.getByRole("menuitem", { name: /light/i }).click();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
        .toBe("light");
      await expect
        .poll(() => page.evaluate(() => localStorage.getItem("geo-theme")))
        .toBe("light");

      // Switch back to dark
      await page.locator("aside").getByRole("button", { name: /Theme:/i }).click();
      await page.getByRole("menuitem", { name: /dark/i }).click();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
        .toBe("dark");
    } else {
      // Mobile: crisp header + Sheet navigation drawer
      const menuBtn = page.getByRole("button", { name: "Open admin navigation" });
      await expect(menuBtn).toBeVisible();
      await menuBtn.click();

      const drawer = page.getByRole("dialog");
      await expect(drawer).toBeVisible();
      await expect(drawer.getByText("Monitoring", { exact: true })).toBeVisible();
      await expect(drawer.getByText("Carrier & Ops", { exact: true })).toBeVisible();
      await expect(drawer.getByText("System", { exact: true })).toBeVisible();
      await expect(drawer.getByText(/Step-up active/i)).toBeVisible();

      const mobileNav = drawer.getByRole("navigation", { name: "Admin mobile" });
      await expect(mobileNav.getByRole("link", { name: "Overview" })).toHaveAttribute(
        "aria-current",
        "page",
      );

      // Theme buttons inside drawer switch theme live
      await drawer.getByRole("button", { name: "light" }).click();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
        .toBe("light");
      await drawer.getByRole("button", { name: "dark" }).click();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.dataset.theme))
        .toBe("dark");

      // Crossing lg breakpoint (e.g. rotating tablet to landscape) auto-closes the drawer
      await page.setViewportSize({ width: 1280, height: 800 });
      await expect(drawer).toBeHidden();
      await page.setViewportSize({ width: vw, height: 740 });
      await menuBtn.click();
      await expect(drawer).toBeVisible();

      // Navigating from drawer closes the Sheet automatically
      await mobileNav.getByRole("link", { name: "Subscriptions" }).click();
      await expect(page).toHaveURL(/\/admin\/subscriptions$/);
      await expect(drawer).toBeHidden();

      // Return to Overview to verify KPI tile navigation
      await page.goto(`${ADMIN_BASE}/admin/`, { waitUntil: "networkidle" });
    }

    // Overview KPI tile navigates cleanly to Health
    await page.getByRole("link", { name: /System health/i }).click();
    await expect(page).toHaveURL(/\/admin\/health$/);
    await expect(page.getByRole("heading", { level: 1, name: "Health" })).toBeVisible();
  });

  test("Journey 2: Subscriptions focus rings, validation, create & destructive Revoke confirmation Dialog", async ({
    page,
  }) => {
    const fx = buildAdminFixtures();
    const subscriptions = [...fx.subscriptions];
    let createCalls = 0;
    let revokeCalls = 0;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = req.url();
      const method = req.method();
      const respond = (body: unknown, status = 200) =>
        route.fulfill({
          status,
          contentType: "application/json",
          body: JSON.stringify(body),
        });

      if (url.includes("/api/v1/auth/me")) return respond(fx.meUnlocked);
      if (url.includes("/api/v1/devices")) return respond(fx.devices);
      if (url.includes("/api/v1/admin/subscriptions") && method === "GET") {
        return respond({ subscriptions });
      }
      if (url.includes("/api/v1/admin/subscriptions") && method === "POST") {
        createCalls += 1;
        const body = (req.postDataJSON() ?? {}) as Record<string, string>;
        const created = {
          id: "cccccccc-cccc-4ccc-8ccc-ccccccccccc3",
          owner_id: fx.meUnlocked.owner_id,
          device_id: body.device_id ?? "",
          provider: "simulator",
          external_id: "sim-sub-0003",
          event_type: body.event_type ?? "org.camaraproject.geofencing.v0.area-entered",
          status: "active",
          callback_url: body.callback_url ?? "",
          simulated: true,
          mode: "simulator",
          created_at: "2026-12-15T18:15:00.000Z",
          updated_at: "2026-12-15T18:15:00.000Z",
        };
        subscriptions.unshift(created);
        return respond(created, 201);
      }
      if (url.includes("/api/v1/admin/subscriptions/") && method === "DELETE") {
        revokeCalls += 1;
        const id = url.split("/").pop();
        const target = subscriptions.find((s) => s.id === id);
        if (target) target.status = "revoked";
        return respond({ status: "revoked" });
      }
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/subscriptions`, { waitUntil: "networkidle" });

    // Verify keyboard :focus-visible outline works on form controls (no focus:outline-none regression)
    const eventSelect = page.locator("#sub-event-type");
    await eventSelect.focus();
    // Tab to next control and shift-Tab back so :focus-visible engages via keyboard
    await page.keyboard.press("Tab");
    await page.keyboard.press("Shift+Tab");
    const focusOutline = await eventSelect.evaluate((el) => {
      const cs = getComputedStyle(el);
      return {
        focusVisible: el.matches(":focus-visible"),
        outlineStyle: cs.outlineStyle,
        outlineWidth: parseFloat(cs.outlineWidth),
      };
    });
    expect(focusOutline.focusVisible).toBe(true);
    expect(focusOutline.outlineStyle).toBe("solid");
    expect(focusOutline.outlineWidth).toBeGreaterThanOrEqual(2);

    // Invalid callback URL shows inline alert without submitting POST
    const callbackInput = page.locator("#sub-callback-url");
    await callbackInput.fill("ftp://invalid.example");
    await page.getByRole("button", { name: "Create subscription" }).click();
    await expect(page.getByRole("alert")).toContainText("http:// or https://");
    expect(createCalls).toBe(0);

    // Valid creation succeeds and updates list
    await callbackInput.fill("https://hooks.internal.example/camara");
    await page.getByRole("button", { name: "Create subscription" }).click();
    await expect.poll(() => createCalls).toBe(1);
    await expect(
      page.getByRole("status").filter({ hasText: /Registered Simulated subscription/i }),
    ).toBeVisible();
    await expect(page.getByText("3 subscriptions")).toBeVisible();

    // Destructive Revoke opens confirmation Dialog; Cancel does NOT call DELETE
    const firstRevokeBtn = page
      .getByRole("button", { name: /^Revoke subscription / })
      .first();
    await firstRevokeBtn.click();

    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("heading", { name: "Revoke subscription?" })).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
    expect(revokeCalls).toBe(0);

    // Confirm revoke calls DELETE and closes dialog
    await firstRevokeBtn.click();
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Confirm revoke" }).click();
    await expect.poll(() => revokeCalls).toBe(1);
    await expect(dialog).toBeHidden();
  });

  test("Journey 3: Events status filter pills, search query & Clear filters empty-state recovery", async ({
    page,
  }) => {
    await stubAdminApi(page);
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/events`, { waitUntil: "networkidle" });

    await expect(page.getByText("3 events")).toBeVisible();

    // Filter by Consent denied
    const consentBtn = page.getByRole("button", { name: "Consent denied (1)" });
    await consentBtn.click();
    await expect(consentBtn).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText("Showing 1 of 3 events")).toBeVisible();

    // Unmatched search triggers EmptyState with >= 44px Clear filters action
    const searchInput = page.getByPlaceholder("Filter by event type, device, or ID…");
    await searchInput.fill("no-such-event-xyz");
    await expect(page.getByText("No matching carrier events")).toBeVisible();

    const emptyClearBtn = page.getByRole("button", { name: "Clear filters" }).last();
    const box = await emptyClearBtn.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    await emptyClearBtn.click();

    await expect(page.getByText("3 events")).toBeVisible();
    await expect(page.getByRole("button", { name: "All (3)" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  });

  test("Journey 4: Audit integrity failure alert, quick filter & cursor pagination", async ({
    page,
  }) => {
    const fx = buildAdminFixtures();
    let seenCursor: string | null = null;

    await page.route("**/api/**", async (route) => {
      const url = new URL(route.request().url());
      const respond = (body: unknown, status = 200) =>
        route.fulfill({
          status,
          contentType: "application/json",
          body: JSON.stringify(body),
        });

      if (url.pathname.includes("/api/v1/auth/me")) return respond(fx.meUnlocked);
      if (url.pathname.includes("/api/v1/admin/audit")) {
        const cursor = url.searchParams.get("cursor");
        if (cursor) {
          seenCursor = cursor;
          return respond({
            chain_status: "verified",
            events: [
              {
                id: 1039,
                action: "auth.owner_login",
                actor: "owner",
                resource_type: "session",
                resource_id: "sess-older-01",
                created_at: "2026-12-15T16:10:00.000Z",
                hash: "audit-chain-hash-row-1039-sample",
                prev_hash: "",
              },
            ],
            next_cursor: "",
          });
        }
        return respond({
          ...fx.audit,
          chain_status: "integrity_failed",
        });
      }
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/audit`, { waitUntil: "networkidle" });

    // Critical integrity failure banner
    await expect(page.getByRole("alert")).toContainText(
      "CRITICAL: Audit chain integrity verification failed",
    );
    await expect(page.getByText("Latest page").first()).toBeVisible();

    // Quick filter narrows results
    const filterInput = page.getByPlaceholder("Filter by action, actor, or resource…");
    await filterInput.fill("step_up");
    await expect(page.getByText("Showing 1 of 2 events")).toBeVisible();
    await page.getByRole("button", { name: "Clear filter" }).click();
    await expect(page.getByText("2 events")).toBeVisible();

    // Cursor pagination loads older page and returns cleanly
    await page.getByRole("button", { name: "Load older events" }).click();
    await expect.poll(() => seenCursor).toBe("1040");
    await expect(page.getByText("Older page (cursor)").first()).toBeVisible();
    const vw = page.viewportSize()?.width ?? 1280;
    const activeContainer =
      vw >= 1024 ? page.locator("table") : page.locator('ul[aria-label="Audit log events"]');
    await expect(activeContainer.getByText("auth.owner_login")).toBeVisible();

    await page.getByRole("button", { name: "Back to latest" }).click();
    await expect(page.getByText("Latest page").first()).toBeVisible();
  });

  test("Journey 5: Backups unconfigured/unreadable empty states contain zero internal service jargon", async ({
    page,
  }) => {
    const fx = buildAdminFixtures();
    let mode: "unconfigured" | "unreadable" = "unconfigured";

    await page.route("**/api/**", async (route) => {
      const url = route.request().url();
      const respond = (body: unknown) =>
        route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(body),
        });
      if (url.includes("/api/v1/auth/me")) return respond(fx.meUnlocked);
      if (url.includes("/api/v1/admin/backups")) {
        return respond(
          mode === "unconfigured"
            ? { backup_dir_configured: false, readable: false, retention_days: 7, backups: [] }
            : { backup_dir_configured: true, readable: false, retention_days: 7, backups: [] },
        );
      }
      return respond({});
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/backups`, { waitUntil: "networkidle" });

    await expect(page.getByText("Backup directory not configured")).toBeVisible();
    await expect(page.locator("main")).not.toContainText("core-api");

    mode = "unreadable";
    await page.getByRole("button", { name: "Refresh" }).click();
    await expect(page.getByText("Backup directory unreadable")).toBeVisible();
    await expect(page.locator("main")).not.toContainText("core-api");
  });

  test("Journey 6: Expired step-up 403 auto-recovery, 503 vs offline gates & End step-up session", async ({
    page,
  }) => {
    const fx = buildAdminFixtures();
    let stepUpActive = true;
    let clearAttempts = 0;
    let clearSucceeded = false;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = req.url();
      const respond = (body: unknown, status = 200) =>
        route.fulfill({
          status,
          contentType: "application/json",
          body: JSON.stringify(body),
        });

      if (url.includes("/api/v1/auth/me")) {
        return respond(stepUpActive ? fx.meUnlocked : fx.meLocked);
      }
      if (url.includes("/api/v1/auth/step-up/clear") && req.method() === "POST") {
        clearAttempts += 1;
        if (clearAttempts === 1) {
          return respond({ error: "service_unavailable" }, 503);
        }
        clearSucceeded = true;
        stepUpActive = false;
        return respond({ step_up_active: false });
      }
      if (url.includes("/api/v1/admin/metrics")) {
        return respond({ error: "step_up_required", message: "Fresh passkey required" }, 403);
      }
      if (url.includes("/api/v1/admin/health")) return respond(fx.health);
      if (url.includes("/api/v1/admin/carriers")) return respond(fx.carriers);
      if (url.includes("/api/v1/admin/audit")) return respond(fx.audit);
      if (url.includes("/api/v1/devices")) return respond(fx.devices);
      return respond({});
    });

    // 1. Mid-session 403 step-up expiry offers direct "Verify with passkey" recovery to /admin/step-up
    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/metrics`, { waitUntil: "networkidle" });

    await expect(page.getByText("Verification required")).toBeVisible();
    const verifyBtn = page.getByRole("button", { name: "Verify with passkey" });
    await expect(verifyBtn).toBeVisible();
    const btnBox = await verifyBtn.boundingBox();
    expect(btnBox?.height ?? 0).toBeGreaterThanOrEqual(43.5);

    stepUpActive = false;
    await verifyBtn.click();
    await expect(page).toHaveURL(/\/admin\/step-up$/);
    await expect(page.getByRole("heading", { level: 1, name: "Admin verification" })).toBeVisible();

    // 2. End step-up session shows 503 error visibly (inside open mobile drawer or desktop main), then succeeds on retry
    stepUpActive = true;
    await page.goto(`${ADMIN_BASE}/admin/`, { waitUntil: "networkidle" });
    await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();

    const vw = page.viewportSize()?.width ?? 1280;
    if (vw < 1024) {
      await page.getByRole("button", { name: "Open admin navigation" }).click();
      const drawer = page.getByRole("dialog");
      const endBtn = drawer.getByRole("button", { name: "End step-up session" });
      await endBtn.click();
      await expect(drawer.getByRole("alert")).toContainText("Service unavailable. Try again shortly.");
      await endBtn.click();
    } else {
      const endBtn = page.locator("aside").getByRole("button", { name: "End step-up session" });
      await endBtn.click();
      await expect(page.locator("main").getByRole("alert")).toContainText(
        "Service unavailable. Try again shortly.",
      );
      await endBtn.click();
    }
    await expect.poll(() => clearSucceeded).toBe(true);
    await expect(page).toHaveURL(/\/admin\/step-up$/);
  });

  test("Journey 6b: HTTP 503 vs offline gate views keep URL and render crisp accessible cards", async ({
    page,
  }) => {
    let mode: "503" | "offline" = "503";

    await page.route("**/api/**", async (route) => {
      if (mode === "offline") {
        return route.abort("internetdisconnected");
      }
      return route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({ error: "service_unavailable" }),
      });
    });

    await setThemeBeforeLoad(page, "dark");
    await page.goto(`${ADMIN_BASE}/admin/health`, { waitUntil: "networkidle" });

    await expect(page).toHaveURL(/\/admin\/health$/);
    await expect(page.getByRole("heading", { level: 1, name: "Service unavailable" })).toBeVisible();
    await expect(page.getByRole("alert")).toContainText("Service unavailable. Try again shortly.");
    await expect(page.locator("main")).not.toContainText(/offline|passkey/i);

    mode = "offline";
    await page.getByRole("button", { name: "Retry" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Offline" })).toBeVisible();
    await expect(page.getByRole("alert")).toContainText("You appear to be offline.");
  });
});
