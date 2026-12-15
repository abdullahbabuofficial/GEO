import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const WIDTHS = new Set(["mobile-360", "tablet-768", "laptop-1280"]);

const SIGNED_IN_OWNER = {
  owner_id: "00000000-0000-4000-8000-000000000001",
  display_name: "Owner",
  setup_completed: true,
  step_up_active: false,
  theme_preference: "dark",
  authenticated: true,
};

const ENROLL_FIXTURE = {
  device_id: "11111111-1111-4111-8111-111111111111",
  enrollment_token: "sample-enroll-e2e-token",
  expires_at: "2026-12-15T10:30:00.000Z",
  qr_payload:
    "geo-sentinel://enroll?token=sample-enroll-e2e-token&device=11111111-1111-4111-8111-111111111111",
};

test.use({ serviceWorkers: "block" });

interface CapturedRequests {
  startBodies: Array<Record<string, unknown>>;
  confirmBodies: Array<Record<string, unknown>>;
}

async function stubEnrollApi(page: Page): Promise<CapturedRequests> {
  const captured: CapturedRequests = {
    startBodies: [],
    confirmBodies: [],
  };

  await page.route("**/api/**", async (route) => {
    const req = route.request();
    const url = req.url();
    const method = req.method();

    if (url.includes("/api/v1/auth/me")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(SIGNED_IN_OWNER),
      });
      return;
    }

    if (url.includes("/api/v1/devices/enroll/start") && method === "POST") {
      const parsed = (req.postDataJSON() ?? {}) as Record<string, unknown>;
      captured.startBodies.push(parsed);
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify(ENROLL_FIXTURE),
      });
      return;
    }

    if (url.includes("/api/v1/devices/enroll/confirm") && method === "POST") {
      const parsed = (req.postDataJSON() ?? {}) as Record<string, unknown>;
      captured.confirmBodies.push(parsed);
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          id: ENROLL_FIXTURE.device_id,
          owner_id: SIGNED_IN_OWNER.owner_id,
          label: typeof parsed.device_label === "string" ? parsed.device_label : "Simulator device",
          platform: typeof parsed.platform === "string" ? parsed.platform : "simulator",
          status: "active",
          created_at: "2026-12-15T10:00:00.000Z",
        }),
      });
      return;
    }

    if (url.includes("/api/v1/devices") && method === "GET") {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ devices: [] }),
      });
      return;
    }

    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: "{}",
    });
  });

  return captured;
}

test.describe("enrollment token", () => {
  test("start renders token, expiry, scannable SVG QR, copy status, and passes axe with zero violations", async ({
    page,
    context,
  }, testInfo) => {
    test.skip(
      !process.env.GEO_E2E_LIVE,
      "Set GEO_E2E_LIVE=1 with the user app preview server running",
    );
    test.skip(!WIDTHS.has(testInfo.project.name), "Runs at 360, 768, and 1280");

    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    const captured = await stubEnrollApi(page);

    await page.goto(`${USER_BASE}/app/enroll`, { waitUntil: "domcontentloaded" });

    const start = page.getByRole("button", { name: "Start enrollment" });
    await expect(start).toBeVisible();

    const responsePromise = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/devices/enroll/start") &&
        response.request().method() === "POST",
    );
    await start.click();
    const response = await responsePromise;
    expect(response.status()).toBe(201);
    const payload = (await response.json()) as typeof ENROLL_FIXTURE;
    expect(payload.enrollment_token).toBe(ENROLL_FIXTURE.enrollment_token);
    expect(payload.qr_payload).toContain(payload.enrollment_token);

    // Real enrollment token rendered verbatim
    const tokenEl = page.getByTestId("enrollment-token");
    await expect(tokenEl).toBeVisible();
    await expect(tokenEl).toHaveText(payload.enrollment_token);

    // Scannable <svg> QR code rendered with real encoded path geometry
    const qrSvg = page.locator('svg[role="img"][aria-label="Device enrollment QR code"]');
    await expect(qrSvg).toBeVisible();
    const qrMeta = await qrSvg.evaluate((el) => {
      const path = el.querySelector("path");
      const rect = el.querySelector("rect");
      const box = el.getBoundingClientRect();
      return {
        tag: el.tagName.toLowerCase(),
        viewBox: el.getAttribute("viewBox") ?? "",
        hasRect: Boolean(rect),
        pathLength: path?.getAttribute("d")?.length ?? 0,
        width: box.width,
        height: box.height,
      };
    });
    expect(qrMeta.tag).toBe("svg");
    expect(qrMeta.hasRect).toBe(true);
    expect(qrMeta.pathLength).toBeGreaterThan(200);
    expect(qrMeta.viewBox).toMatch(/^0 0 \d+ \d+$/);
    expect(qrMeta.width).toBeGreaterThanOrEqual(128);
    expect(qrMeta.height).toBeGreaterThanOrEqual(128);

    // Formatted expiry visible and valid
    const expiry = page.getByText(/^Expires .+/);
    await expect(expiry).toBeVisible();
    await expect(expiry).not.toContainText("Invalid Date");

    // Copy token button meets >= 44px touch target requirement
    const copyButton = page.getByRole("button", { name: "Copy token" });
    await expect(copyButton).toBeVisible();
    await expect(copyButton).toBeEnabled();
    const copyBox = await copyButton.boundingBox();
    expect(copyBox?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(copyBox?.width ?? 0).toBeGreaterThanOrEqual(44);

    // Owner web path never shows client-side confirm buttons or generates synthetic device_public_key
    await expect(page.getByRole("button", { name: /Confirm/i })).toHaveCount(0);
    expect(captured.startBodies).toHaveLength(1);
    expect(captured.startBodies[0]).not.toHaveProperty("device_public_key");
    expect(captured.confirmBodies).toHaveLength(0);

    // Copy writes token to clipboard and announces status
    await copyButton.click();
    await expect(
      page.getByRole("status").filter({ hasText: "Enrollment token copied to clipboard." }),
    ).toBeVisible();
    const copied = await page.evaluate(() => navigator.clipboard.readText());
    expect(copied).toBe(payload.enrollment_token);

    // Zero axe violations across wcag2a, wcag2aa, wcag22aa
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
      .analyze();
    expect(results.violations, JSON.stringify(results.violations, null, 2)).toEqual([]);
  });

  test("simulator quick-confirm omits synthetic device_public_key", async ({ page }, testInfo) => {
    test.skip(
      !process.env.GEO_E2E_LIVE,
      "Set GEO_E2E_LIVE=1 with the user app preview server running",
    );
    test.skip(!WIDTHS.has(testInfo.project.name), "Runs at 360, 768, and 1280");

    const captured = await stubEnrollApi(page);
    await page.goto(`${USER_BASE}/app/enroll`, { waitUntil: "domcontentloaded" });

    await page.getByLabel("Platform").selectOption("simulator");
    await page.getByRole("button", { name: "Start enrollment" }).click();

    const confirmBtn = page.getByRole("button", { name: "Confirm simulator device" });
    await expect(confirmBtn).toBeVisible();
    await confirmBtn.click();

    await expect(page.getByRole("status").filter({ hasText: /is now active\./ })).toBeVisible();
    expect(captured.confirmBodies).toHaveLength(1);
    expect(captured.confirmBodies[0].enrollment_token).toBe(ENROLL_FIXTURE.enrollment_token);
    expect(captured.confirmBodies[0]).not.toHaveProperty("device_public_key");
  });
});
