import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const ADMIN_BASE = process.env.GEO_ADMIN_URL ?? "http://127.0.0.1:5175";
const LOCAL_PUBLIC = "http://localhost:5173";
const LOCAL_ADMIN = "http://localhost:5175";
const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const CORE_BASE = process.env.GEO_CORE_URL ?? "http://127.0.0.1:8080";

const PASSKEY_INCOMPLETE = "The passkey was not completed. Try again or use recovery.";
const PASSKEY_HOST =
  "Open this page as localhost to use a passkey. An IP address cannot complete the ceremony.";
const RATE_LIMITED = "Too many attempts. Wait a moment and try again.";

function rateLimitedBody() {
  return JSON.stringify({
    error: { code: "rate_limited", message: "too many ceremonies" },
  });
}

const loginOptions = {
  ceremonyId: "00000000-0000-4000-8000-0000000000aa",
  challenge: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  timeout: 400,
  rpId: "localhost",
  userVerification: "preferred",
  allowCredentials: [] as Array<{ type: string; id: string }>,
};

async function reachable(url: string): Promise<boolean> {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(2000) });
    return res.ok || res.status < 500;
  } catch {
    return false;
  }
}

test.describe("passkey ceremony stays on the page", () => {
  test.beforeEach(async () => {
    test.skip(!(await reachable(PUBLIC_BASE)), "public app is not running");
  });

  test("WebAuthn unavailable keeps the URL on /login and shows an alert", async ({ page }) => {
    let verifyCalled = false;
    await page.route("**/api/v1/auth/login/options", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(loginOptions),
      }),
    );
    await page.route("**/api/v1/auth/login/verify", (route) => {
      verifyCalled = true;
      return route.fulfill({
        status: 401,
        contentType: "application/json",
        body: JSON.stringify({ error: "unauthorized" }),
      });
    });

    test.skip(!(await reachable(LOCAL_PUBLIC)), "public app is not on localhost:5173");
    await page.goto(`${LOCAL_PUBLIC}/login`);
    await page.getByRole("button", { name: "Continue with passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(PASSKEY_INCOMPLETE);
    await expect(page).toHaveURL(/\/login$/);
    expect(page.url()).not.toContain("/app");
    expect(page.url()).not.toContain("/admin/health");
    expect(verifyCalled).toBe(false);

    if (new URL(PUBLIC_BASE).hostname !== "localhost") {
      await page.goto(`${PUBLIC_BASE}/login`);
      await page.getByRole("button", { name: "Continue with passkey" }).click();
      await expect(page.getByRole("alert")).toHaveText(PASSKEY_HOST);
      await expect(page).toHaveURL(/\/login$/);
    }

    if ((await reachable(`${CORE_BASE}/healthz`)) && (await reachable(USER_BASE))) {
      const user = await page.context().newPage();
      await user.goto(`${USER_BASE}/app`);
      await expect(user.getByRole("heading", { name: "Sign in required" })).toBeVisible();
      const me = await user.evaluate(async () => {
        const res = await fetch("/api/v1/auth/me", { credentials: "include" });
        return { status: res.status, body: (await res.json()) as { owner_id?: string } };
      });
      expect(me.body.owner_id ?? "").toBe("");
      await user.close();
    }
  });

  test("setup posts nothing when the authenticator does not return a credential", async ({ page }) => {
    const setupBodies: string[] = [];
    await page.route("**/api/v1/auth/**", async (route) => {
      const path = new URL(route.request().url()).pathname;
      if (path === "/api/v1/auth/me") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            setup_required: true,
            setup_completed: false,
            authenticated: false,
          }),
        });
      }
      if (path === "/api/v1/auth/setup/options") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            ceremonyId: "00000000-0000-4000-8000-000000000010",
            challenge: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
            rp: { name: "GEO Sentinel", id: "localhost" },
            user: { id: "dXNlcg", name: "Owner", displayName: "Owner" },
            pubKeyCredParams: [{ type: "public-key", alg: -7 }],
            timeout: 400,
            attestation: "none",
          }),
        });
      }
      if (path === "/api/v1/auth/setup") {
        setupBodies.push(route.request().postData() ?? "");
        return route.fulfill({
          status: 400,
          contentType: "application/json",
          body: JSON.stringify({ error: "should_not_post" }),
        });
      }
      return route.continue();
    });

    const onLocalhost = new URL(PUBLIC_BASE).hostname === "localhost";
    if (onLocalhost) {
      await page.addInitScript(() => {
        if (!navigator.credentials) return;
        navigator.credentials.create = () =>
          Promise.reject(new DOMException("The operation was aborted.", "NotAllowedError"));
      });
    }
    await page.goto(`${PUBLIC_BASE}/setup`);
    await page.getByLabel("Bootstrap token").fill("bootstrap-token");
    await page.getByLabel("Display name").fill("Owner");
    await page.getByRole("button", { name: "Create owner & register passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(onLocalhost ? PASSKEY_INCOMPLETE : PASSKEY_HOST);
    await expect(page).toHaveURL(/\/setup$/);
    expect(setupBodies).toEqual([]);
    expect(setupBodies.join("")).not.toContain("scaffold");
  });
});

test.describe("admin step-up", () => {
  test("a dismissed ceremony does not open admin health", async ({ page }) => {
    test.skip(!(await reachable(ADMIN_BASE)), "admin app is not running");
    await page.route("**/api/v1/auth/me", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          owner_id: "11111111-1111-4111-8111-111111111111",
          display_name: "Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          session_id: "22222222-2222-4222-8222-222222222222",
          authenticated: true,
        }),
      }),
    );
    await page.route("**/api/v1/auth/login/options", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ ...loginOptions, stepUp: true }),
      }),
    );
    await page.route("**/api/v1/auth/login/verify", (route) =>
      route.fulfill({
        status: 401,
        contentType: "application/json",
        body: JSON.stringify({ error: "unauthorized" }),
      }),
    );

    test.skip(!(await reachable(LOCAL_ADMIN)), "admin app is not on localhost:5175");
    await page.goto(`${LOCAL_ADMIN}/admin/step-up`);
    await page.getByRole("button", { name: "Verify with passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(PASSKEY_INCOMPLETE);
    await expect(page).toHaveURL(/\/admin\/step-up$/);
    expect(page.url()).not.toContain("/admin/health");
    expect(page.url()).not.toContain("/app");
  });

  test("a rate-limited ceremony stays on step-up with a retry message", async ({ page }) => {
    test.skip(!(await reachable(ADMIN_BASE)), "admin app is not running");
    await page.route("**/api/v1/auth/me", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          owner_id: "11111111-1111-4111-8111-111111111111",
          display_name: "Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          session_id: "22222222-2222-4222-8222-222222222222",
          authenticated: true,
        }),
      }),
    );
    await page.route("**/api/v1/auth/login/options", (route) =>
      route.fulfill({
        status: 429,
        contentType: "application/json",
        body: rateLimitedBody(),
      }),
    );

    await page.goto(`${ADMIN_BASE}/admin/step-up`);
    await page.getByRole("button", { name: "Verify with passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(RATE_LIMITED);
    await expect(page).toHaveURL(/\/admin\/step-up$/);
  });
});

test.describe("ceremony rate limit", () => {
  test.beforeEach(async () => {
    test.skip(!(await reachable(PUBLIC_BASE)), "public app is not running");
  });

  test("login stays on /login when creating a ceremony is rate limited", async ({ page }) => {
    let verifyCalled = false;
    await page.route("**/api/v1/auth/login/options", (route) =>
      route.fulfill({
        status: 429,
        contentType: "application/json",
        body: rateLimitedBody(),
      }),
    );
    await page.route("**/api/v1/auth/login/verify", (route) => {
      verifyCalled = true;
      return route.fulfill({ status: 401, body: "{}" });
    });

    await page.goto(`${PUBLIC_BASE}/login`);
    await page.getByRole("button", { name: "Continue with passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(RATE_LIMITED);
    await expect(page).toHaveURL(/\/login$/);
    expect(verifyCalled).toBe(false);
  });

  test("setup stays on /setup when creating a ceremony is rate limited", async ({ page }) => {
    let setupPosted = false;
    await page.route("**/api/v1/auth/**", async (route) => {
      const path = new URL(route.request().url()).pathname;
      if (path === "/api/v1/auth/me") {
        return route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            setup_required: true,
            setup_completed: false,
            authenticated: false,
          }),
        });
      }
      if (path === "/api/v1/auth/setup/options") {
        return route.fulfill({
          status: 429,
          contentType: "application/json",
          body: rateLimitedBody(),
        });
      }
      if (path === "/api/v1/auth/setup") {
        setupPosted = true;
      }
      return route.fulfill({ status: 500, body: "{}" });
    });

    await page.goto(`${PUBLIC_BASE}/setup`);
    await page.getByLabel("Bootstrap token").fill("bootstrap-token");
    await page.getByLabel("Display name").fill("Owner");
    await page.getByRole("button", { name: "Create owner & register passkey" }).click();
    await expect(page.getByRole("alert")).toHaveText(RATE_LIMITED);
    await expect(page).toHaveURL(/\/setup$/);
    expect(setupPosted).toBe(false);
  });
});

test.describe("passkey pages axe", () => {
  test("login has no serious axe violations", async ({ page }) => {
    test.skip(!(await reachable(PUBLIC_BASE)), "public app is not running");
    await page.goto(`${PUBLIC_BASE}/login`);
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
      .analyze();
    const severe = results.violations.filter((v) =>
      ["critical", "serious"].includes(v.impact ?? ""),
    );
    expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
  });

  test("setup has no serious axe violations", async ({ page }) => {
    test.skip(!(await reachable(PUBLIC_BASE)), "public app is not running");
    await page.route("**/api/v1/auth/me", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          setup_required: true,
          setup_completed: false,
          authenticated: false,
        }),
      }),
    );
    await page.goto(`${PUBLIC_BASE}/setup`);
    await expect(page.getByRole("button", { name: "Create owner & register passkey" })).toBeVisible();
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
      .analyze();
    const severe = results.violations.filter((v) =>
      ["critical", "serious"].includes(v.impact ?? ""),
    );
    expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
  });

  test("step-up has no serious axe violations", async ({ page }) => {
    test.skip(!(await reachable(ADMIN_BASE)), "admin app is not running");
    await page.goto(`${ADMIN_BASE}/admin/step-up`);
    await expect(page.getByRole("button", { name: "Verify with passkey" })).toBeVisible();
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
      .analyze();
    const severe = results.violations.filter((v) =>
      ["critical", "serious"].includes(v.impact ?? ""),
    );
    expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
  });
});

test("virtual authenticator signs in against the verifying server", async ({ page }, testInfo) => {
  test.skip(
    testInfo.project.name !== "laptop-1280",
    "positive path runs once so one-time bootstrap is not raced across viewports",
  );
  const coreUp = await reachable(`${CORE_BASE}/healthz`);
  test.skip(
    !coreUp,
    "core-api from PR #22 is not running, so the virtual-authenticator positive path is skipped",
  );
  test.skip(!(await reachable("http://localhost:5173/login")), "public app is not on localhost:5173");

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

  await page.goto("http://localhost:5173/setup");
  await page.getByLabel("Bootstrap token").fill(process.env.GEO_OWNER_BOOTSTRAP_TOKEN ?? "uxp02-bootstrap-token");
  await page.getByLabel("Display name").fill("Owner");
  await page.getByRole("button", { name: "Create owner & register passkey" }).click();
  await expect(page.getByRole("heading", { name: "Owner created" })).toBeVisible({ timeout: 20_000 });

  await page.goto("http://localhost:5173/login");
  await page.getByRole("button", { name: "Continue with passkey" }).click();
  await page.waitForURL(/:5174\/app/, { timeout: 20_000 });
  expect(page.url()).not.toContain("/login");
});
