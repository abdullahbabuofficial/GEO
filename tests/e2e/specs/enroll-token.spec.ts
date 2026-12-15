import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const BOOTSTRAP = process.env.GEO_OWNER_BOOTSTRAP_TOKEN ?? "";
const WIDTHS = new Set(["mobile-360", "tablet-768", "laptop-1280"]);

async function signIn(page: Page) {
  const result = await page.evaluate(async (bootstrap) => {
    await fetch("/api/v1/auth/me", { credentials: "include" });
    const csrf = decodeURIComponent(
      document.cookie.match(/(?:^|; )geo_csrf=([^;]*)/)?.[1] ?? "",
    );
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (csrf) headers["X-CSRF-Token"] = csrf;

    if (bootstrap) {
      const setup = await fetch("/api/v1/auth/setup", {
        method: "POST",
        credentials: "include",
        headers,
        body: JSON.stringify({
          bootstrap_token: bootstrap,
          display_name: "Owner",
          attestation: { type: "public-key" },
        }),
      });
      if (setup.ok) return { ok: true };
    }

    const opt = await fetch("/api/v1/auth/login/options", {
      method: "POST",
      credentials: "include",
      headers,
      body: "{}",
    });
    const options = (await opt.json()) as { ceremonyId?: string; session_challenge_id?: string };
    const ceremonyId = options.ceremonyId || options.session_challenge_id || "";
    const verify = await fetch("/api/v1/auth/login/verify", {
      method: "POST",
      credentials: "include",
      headers,
      body: JSON.stringify({ ceremonyId, credentialId: "scaffold" }),
    });
    return { ok: verify.ok };
  }, BOOTSTRAP);

  expect(result.ok, "owner session").toBe(true);
}

test.describe("enrollment token", () => {
  test("start shows the token, copy writes it, and expiry stays visible", async ({
    page,
    context,
  }, testInfo) => {
    test.skip(
      !process.env.GEO_E2E_LIVE,
      "Set GEO_E2E_LIVE=1 with core-api and the user app running",
    );
    test.skip(!WIDTHS.has(testInfo.project.name), "Runs at 360, 768, and 1280");

    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.goto(`${USER_BASE}/app/enroll`, { waitUntil: "networkidle" });
    await signIn(page);
    await page.reload({ waitUntil: "networkidle" });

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
    const payload = (await response.json()) as {
      device_id: string;
      enrollment_token: string;
      expires_at: string;
      qr_payload: string;
    };
    expect(payload.enrollment_token).toBeTruthy();
    expect(payload.qr_payload).toContain(payload.enrollment_token);

    await expect(page.getByText(payload.enrollment_token, { exact: true })).toBeVisible();
    await expect(page.getByRole("img", { name: "Enrollment QR code" })).toBeVisible();
    await expect(page.locator("time")).toHaveAttribute("datetime", payload.expires_at);
    await expect(page.getByText(/^Expires /)).toBeVisible();
    await expect(page.getByRole("button", { name: "Confirm on this PWA" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Confirm simulator" })).toHaveCount(0);

    await page.getByRole("button", { name: "Copy token" }).click();
    await expect(page.getByText("Enrollment token copied")).toBeVisible();
    const copied = await page.evaluate(() => navigator.clipboard.readText());
    expect(copied).toBe(payload.enrollment_token);

    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
      .analyze();
    const severe = results.violations.filter((violation) =>
      ["critical", "serious"].includes(violation.impact ?? ""),
    );
    expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
  });
});
