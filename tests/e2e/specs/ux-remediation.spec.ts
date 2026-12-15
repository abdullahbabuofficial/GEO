import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";

const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const ADMIN_BASE = process.env.GEO_ADMIN_URL ?? "http://127.0.0.1:5175";

const SIGNED_IN_OWNER = {
  owner_id: "00000000-0000-4000-8000-000000000001",
  display_name: "Owner",
  setup_completed: true,
  step_up_active: false,
  theme_preference: "dark",
  authenticated: true,
};

const STEPPED_UP_OWNER = {
  ...SIGNED_IN_OWNER,
  step_up_active: true,
  step_up_expires_at: "2026-12-15T12:00:00.000Z",
};

const FIXTURE_RECOVERY_CODES = [
  "GEO-REC-1111-AAAA",
  "GEO-REC-2222-BBBB",
  "GEO-REC-3333-CCCC",
  "GEO-REC-4444-DDDD",
  "GEO-REC-5555-EEEE",
  "GEO-REC-6666-FFFF",
];

const ADMIN_HEALTH_FIXTURE = {
  status: "ok",
  checked_at: "2026-12-15T09:30:00.000Z",
  version: "0.1.0-e2e",
  components: [
    {
      name: "core-api",
      status: "ok",
      latency_ms: 12,
      checked_at: "2026-12-15T09:30:00.000Z",
    },
    {
      name: "camara-upstream",
      status: "ok",
      latency_ms: 47,
      checked_at: "2026-12-15T09:30:00.000Z",
      simulated: true,
      detail: "Local carrier simulator probe",
    },
  ],
};

test.use({ serviceWorkers: "block" });

/**
 * WebAuthn rejects IP literals such as 127.0.0.1 as a relying party ID.
 * Mapping 127.0.0.1 -> localhost reaches the exact same local preview server
 * while satisfying Chromium's effective-domain WebAuthn check.
 */
function toWebAuthnBase(rawUrl: string): { base: string; rpId: string } {
  const parsed = new URL(rawUrl);
  if (parsed.hostname === "127.0.0.1") {
    parsed.hostname = "localhost";
  }
  const base = parsed.toString().replace(/\/$/, "");
  return { base, rpId: parsed.hostname };
}

async function stubSignedInUserApi(page: Page) {
  await page.route("**/api/**", async (route) => {
    const url = route.request().url();
    if (url.includes("/api/v1/auth/me")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(SIGNED_IN_OWNER),
      });
      return;
    }
    if (url.includes("/api/v1/devices")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ devices: [] }),
      });
      return;
    }
    if (url.includes("/api/v1/alerts")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ alerts: [] }),
      });
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: "{}",
    });
  });
}

async function stubUnlockedAdminHealthApi(page: Page) {
  await page.route("**/api/**", async (route) => {
    const url = route.request().url();
    if (url.includes("/api/v1/auth/me")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(STEPPED_UP_OWNER),
      });
      return;
    }
    if (url.includes("/api/v1/admin/health")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(ADMIN_HEALTH_FIXTURE),
      });
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: "{}",
    });
  });
}

async function expectDocumentStructure(page: Page, expectedHeading: string) {
  await expect(page.locator("main#main-content")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).toHaveText(expectedHeading);
  await expect
    .poll(async () => page.title())
    .toBe(`${expectedHeading} · GEO Sentinel`);
  const title = await page.title();
  expect(title).toContain("· GEO Sentinel");
  expect(title.startsWith(expectedHeading)).toBe(true);
}

test.describe("UX remediation verification (UXP-07, 11, 14, 15, 16, 20, 21, 22)", () => {
  test.skip(
    !process.env.GEO_E2E_LIVE,
    "Set GEO_E2E_LIVE=1 with public, user, and admin preview servers running",
  );

  test("UXP-07: SetupPage virtual WebAuthn registers passkey, reveals recovery codes with Copy/Download/Ack gate, and never leaks codes", async ({
    page,
    context,
  }) => {
    const { base: publicBase, rpId } = toWebAuthnBase(PUBLIC_BASE);
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);

    const cdp = await context.newCDPSession(page);
    await cdp.send("WebAuthn.enable");
    await cdp.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    });

    let setupCompleted = false;
    let capturedSetupBody: Record<string, unknown> | null = null;

    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = req.url();
      const method = req.method();

      if (url.includes("/api/v1/auth/me")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(
            setupCompleted
              ? SIGNED_IN_OWNER
              : {
                  setup_required: true,
                  setup_disabled: false,
                  setup_completed: false,
                  authenticated: false,
                },
          ),
        });
        return;
      }

      if (url.includes("/api/v1/auth/setup/options") && method === "POST") {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            ceremonyId: "ceremony-uxp07-e2e",
            challenge: "AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA",
            rp: { id: rpId, name: "GEO Sentinel" },
            user: {
              id: "b3duZXItZTJlLTAwMDE",
              name: "owner",
              displayName: "Owner E2E",
            },
            pubKeyCredParams: [
              { type: "public-key", alg: -7 },
              { type: "public-key", alg: -257 },
            ],
            timeout: 60000,
            attestation: "none",
            authenticatorSelection: {
              residentKey: "preferred",
              userVerification: "preferred",
            },
          }),
        });
        return;
      }

      if (url.includes("/api/v1/auth/setup") && method === "POST") {
        capturedSetupBody = (req.postDataJSON() ?? {}) as Record<string, unknown>;
        setupCompleted = true;
        await route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify({
            ownerId: SIGNED_IN_OWNER.owner_id,
            sessionId: "sess-uxp07-e2e",
            expiresAt: "2026-12-16T00:00:00.000Z",
            recoveryCodes: FIXTURE_RECOVERY_CODES,
          }),
        });
        return;
      }

      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: "{}",
      });
    });

    await page.goto(`${publicBase}/setup`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { level: 1, name: "Owner setup" })).toBeVisible();

    await page.getByLabel("One-time setup token").fill("bootstrap-token-e2e-1234");
    await page.getByLabel("Display name").fill("Owner E2E");
    await page.getByRole("button", { name: "Create owner & register passkey" }).click();

    await expect(
      page.getByRole("heading", { name: "Owner created — store your recovery codes" }),
    ).toBeVisible();

    // Verify real serialized WebAuthn attestation was posted from virtual authenticator
    expect(capturedSetupBody).toBeTruthy();
    expect(capturedSetupBody?.ceremonyId).toBe("ceremony-uxp07-e2e");
    const attestation = capturedSetupBody?.attestation as Record<string, unknown> | undefined;
    expect(attestation?.type).toBe("public-key");
    expect(typeof attestation?.id).toBe("string");
    const attResp = attestation?.response as Record<string, unknown> | undefined;
    expect(typeof attResp?.clientDataJSON).toBe("string");
    expect(typeof attResp?.attestationObject).toBe("string");

    // Verify all recovery codes are rendered
    const list = page.getByRole("list", { name: "One-time recovery codes" });
    await expect(list).toBeVisible();
    for (const code of FIXTURE_RECOVERY_CODES) {
      await expect(list.getByText(code, { exact: true })).toBeVisible();
    }

    // Continue button must remain disabled until acknowledgement checkbox is checked
    const continueBtn = page.getByRole("button", { name: "Continue to GEO Sentinel" });
    await expect(continueBtn).toBeDisabled();

    // Copy all writes newline-joined recovery codes to clipboard
    await page.getByRole("button", { name: "Copy all" }).click();
    await expect(
      page.getByRole("status").filter({ hasText: "Recovery codes copied." }),
    ).toBeVisible();
    const copiedText = await page.evaluate(() => navigator.clipboard.readText());
    expect(copiedText).toBe(FIXTURE_RECOVERY_CODES.join("\n"));

    // Download (.txt) generates text file containing all recovery codes
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "Download (.txt)" }).click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("geo-sentinel-recovery-codes.txt");
    const downloadedPath = await download.path();
    expect(downloadedPath).toBeTruthy();
    const downloadedText = readFileSync(downloadedPath as string, "utf8");
    for (const code of FIXTURE_RECOVERY_CODES) {
      expect(downloadedText).toContain(code);
    }
    await expect(
      page.getByRole("status").filter({ hasText: "Recovery codes downloaded." }),
    ).toBeVisible();

    // Still disabled before checking acknowledgement
    await expect(continueBtn).toBeDisabled();

    // Zero code leaks in URL or document.title
    const currentUrl = page.url();
    const currentTitle = await page.title();
    for (const code of FIXTURE_RECOVERY_CODES) {
      expect(currentUrl).not.toContain(code);
      expect(currentTitle).not.toContain(code);
    }

    // Checking acknowledgement enables Continue
    const ackCheckbox = page.getByRole("checkbox", { name: "I have stored these codes" });
    await ackCheckbox.check();
    await expect(ackCheckbox).toBeChecked();
    await expect(continueBtn).toBeEnabled();
  });

  test("UXP-11 & UXP-16: AppShell separates HTTP 503 service unavailable from network abort offline guidance without leaking core-api", async ({
    page,
  }) => {
    let mode: "503" | "abort" = "503";
    let meRequests = 0;

    await page.route("**/api/v1/auth/me", async (route) => {
      meRequests += 1;
      if (mode === "503") {
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({
            error: {
              code: "service_unavailable",
              message: "Upstream temporarily unavailable",
            },
          }),
        });
        return;
      }
      await route.abort("failed");
    });

    await page.goto(`${USER_BASE}/app/`, { waitUntil: "domcontentloaded" });
    await expect(
      page.getByRole("alert").filter({ hasText: "Service unavailable. Try again shortly." }),
    ).toBeVisible();
    await expect(page.getByRole("heading", { level: 1, name: "Service unavailable" })).toBeVisible();
    await expect(page.locator("body")).not.toContainText(/core-api/i);

    // Switch to network abort (status === 0) and trigger Retry
    mode = "abort";
    const beforeRetry = meRequests;
    await page.getByRole("button", { name: "Retry" }).click();
    await expect.poll(() => meRequests).toBeGreaterThan(beforeRetry);

    await expect(page.getByRole("heading", { level: 1, name: "You're offline" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Retry" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Return to Home" })).toBeVisible();
    await expect(page.locator("body")).not.toContainText(/core-api/i);
  });

  test("UXP-11 & UXP-16: LoginPage distinguishes HTTP 503 from network abort without leaking core-api", async ({
    page,
  }) => {
    let mode: "503" | "abort" = "503";

    await page.route("**/api/v1/auth/login/options", async (route) => {
      if (mode === "503") {
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({
            error: {
              code: "service_unavailable",
              message: "Backend maintenance",
            },
          }),
        });
        return;
      }
      await route.abort("failed");
    });

    await page.goto(`${PUBLIC_BASE}/login`, { waitUntil: "domcontentloaded" });
    const passkeyBtn = page.getByRole("button", { name: "Continue with passkey" });
    await expect(passkeyBtn).toBeVisible();

    await passkeyBtn.click();
    await expect(
      page.getByRole("alert").filter({ hasText: "Service unavailable. Try again shortly." }),
    ).toBeVisible();
    await expect(page.locator("body")).not.toContainText(/core-api/i);

    mode = "abort";
    await passkeyBtn.click();
    await expect(
      page
        .getByRole("alert")
        .filter({ hasText: "Passkey sign-in requires a network connection. Reconnect and try again." }),
    ).toBeVisible();
    const offlineLink = page.getByRole("link", { name: "Offline guidance" });
    await expect(offlineLink).toBeVisible();
    await expect(page.locator("body")).not.toContainText(/core-api/i);

    await offlineLink.click();
    await expect(page.getByRole("heading", { level: 1, name: "Offline" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Retry connection" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Return home" })).toBeVisible();
    await expect(page.locator("body")).not.toContainText(/core-api/i);
  });

  test("UXP-14, UXP-15, UXP-20: document.title, single H1, main landmark, and Skip to content first Tab stop across public, user, and admin", async ({
    page,
  }) => {
    // Public /
    await page.goto(`${PUBLIC_BASE}/`, { waitUntil: "domcontentloaded" });
    await expectDocumentStructure(page, "Private location intelligence");

    // Public /login
    await page.goto(`${PUBLIC_BASE}/login`, { waitUntil: "domcontentloaded" });
    await expectDocumentStructure(page, "Passkey sign-in");

    // Signed-in /app/
    await stubSignedInUserApi(page);
    await page.goto(`${USER_BASE}/app/`, { waitUntil: "domcontentloaded" });
    await expectDocumentStructure(page, "Home");

    await page.keyboard.press("Tab");
    const userFirstFocus = await page.evaluate(() => {
      const el = document.activeElement;
      return {
        tag: el?.tagName.toLowerCase() ?? "",
        href: el?.getAttribute("href") ?? "",
        text: el?.textContent?.trim() ?? "",
      };
    });
    expect(userFirstFocus).toEqual({
      tag: "a",
      href: "#main-content",
      text: "Skip to content",
    });

    // Unlocked /admin/health
    await page.unroute("**/api/**");
    await stubUnlockedAdminHealthApi(page);
    await page.goto(`${ADMIN_BASE}/admin/health`, { waitUntil: "domcontentloaded" });
    await expectDocumentStructure(page, "Health");

    await page.keyboard.press("Tab");
    const adminFirstFocus = await page.evaluate(() => {
      const el = document.activeElement;
      return {
        tag: el?.tagName.toLowerCase() ?? "",
        href: el?.getAttribute("href") ?? "",
        text: el?.textContent?.trim() ?? "",
      };
    });
    expect(adminFirstFocus).toEqual({
      tag: "a",
      href: "#main-content",
      text: "Skip to content",
    });
  });

  test("UXP-21: AdminShell reload stays unlocked on /admin/health with latency, Simulated badge, and zero Field Unit Alpha", async ({
    page,
  }) => {
    await stubUnlockedAdminHealthApi(page);

    await page.goto(`${ADMIN_BASE}/admin/health`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { level: 1, name: "Health" })).toBeVisible();

    await page.reload({ waitUntil: "domcontentloaded" });

    // Renders Health immediately without redirecting to step-up prompt
    expect(new URL(page.url()).pathname).toBe("/admin/health");
    await expect(page.getByRole("heading", { level: 1, name: "Health" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Verify with passkey" })).toHaveCount(0);
    await expect(page.getByText("Admin verification")).toHaveCount(0);

    // Displays component latencies and Simulated badge
    await expect(page.getByText("12 ms", { exact: true })).toBeVisible();
    await expect(page.getByText("47 ms", { exact: true })).toBeVisible();
    await expect(page.getByText("Simulated", { exact: true }).first()).toBeVisible();
    await expect(
      page.getByText(
        "Probes marked Simulated check the local carrier simulator, not a live network provider.",
      ),
    ).toBeVisible();

    // Zero hardcoded sample fleet string remains
    await expect(page.getByText(/Field Unit Alpha/i)).toHaveCount(0);
    await expect(page.locator("body")).not.toContainText(/Field Unit Alpha/i);
  });

  test("UXP-22: /app/manifest.webmanifest defines distinct any and maskable 512x512 icon assets", async ({
    request,
  }) => {
    const res = await request.get(`${USER_BASE}/app/manifest.webmanifest`);
    expect(res.status()).toBe(200);
    const manifest = (await res.json()) as {
      icons?: Array<{ src: string; sizes?: string; type?: string; purpose?: string }>;
    };
    const icons = manifest.icons ?? [];
    const any512 = icons.find((icon) => icon.src === "pwa-512.png" && icon.purpose === "any");
    const maskable512 = icons.find(
      (icon) => icon.src === "pwa-512-maskable.png" && icon.purpose === "maskable",
    );

    expect(any512, JSON.stringify(icons)).toBeTruthy();
    expect(maskable512, JSON.stringify(icons)).toBeTruthy();
    expect(any512?.sizes).toBe("512x512");
    expect(maskable512?.sizes).toBe("512x512");
    expect(any512?.src).not.toBe(maskable512?.src);

    // Confirm both distinct icon files are served cleanly by the user preview
    const anyRes = await request.get(`${USER_BASE}/app/${any512!.src}`);
    const maskableRes = await request.get(`${USER_BASE}/app/${maskable512!.src}`);
    expect(anyRes.status()).toBe(200);
    expect(maskableRes.status()).toBe(200);
    expect(anyRes.headers()["content-type"]).toContain("image/png");
    expect(maskableRes.headers()["content-type"]).toContain("image/png");
  });
});
