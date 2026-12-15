import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const USER_BASE = "http://localhost:5174";
const PUBLIC_BASE = "http://localhost:5173";
const BOOTSTRAP = process.env.GEO_OWNER_BOOTSTRAP_TOKEN ?? "uxp02-bootstrap-token";
const WIDTHS = [360, 768, 1280] as const;

async function signInWithPasskey(page: Page) {
  const client = await page.context().newCDPSession(page);
  await client.send("WebAuthn.enable");
  await client.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      ctap2Version: "ctap2_1",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });

  await page.goto(`${PUBLIC_BASE}/setup`, { waitUntil: "networkidle" });
  const token = page.getByLabel("Bootstrap token");
  const already = page.getByRole("heading", { name: "Setup already complete" });
  await expect(token.or(already)).toBeVisible();
  test.skip(
    await already.isVisible(),
    "Owner already exists. This new authenticator has no passkey for that account, so enrollment is not retried.",
  );
  await token.fill(BOOTSTRAP);
  await page.getByLabel("Display name").fill("Owner");
  await page.getByRole("button", { name: "Create owner & register passkey" }).click();
  await expect(page.getByRole("heading", { name: "Owner created" })).toBeVisible({ timeout: 20_000 });
  // Setup sets the session cookie. Do not log in again with a second authenticator.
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
    test.skip(testInfo.project.name !== "laptop-1280", "One passkey signs in, then the test checks 360, 768, and 1280");

    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await signInWithPasskey(page);

    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: width === 360 ? 740 : width === 768 ? 1024 : 800 });
      await page.goto(`${USER_BASE}/app/enroll`, { waitUntil: "networkidle" });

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
    }
  });
});
