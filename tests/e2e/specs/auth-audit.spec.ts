import { expect, test, type Route } from "@playwright/test";

const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const ADMIN_BASE = process.env.GEO_ADMIN_URL ?? "http://127.0.0.1:5175";

test.use({ serviceWorkers: "block" });

function jsonRespond(route: Route, body: unknown, status = 200) {
  return route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });
}

test.describe("Admin & Public Auth Audit Regressions", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");

  test("unauthenticated admin visitor sees Sign in required or Owner setup required instead of Step-Up", async ({
    page,
  }) => {
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: true,
          setup_required: false,
          setup_disabled: true,
        });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${ADMIN_BASE}/admin/audit?cursor=20`, { waitUntil: "networkidle" });
    await expect(page.getByRole("heading", { level: 1, name: "Sign in required" })).toBeVisible();
    await expect(page).not.toHaveURL(/\/admin\/step-up$/);
    const signInLink = page.getByRole("link", { name: "Sign in with passkey" });
    await expect(signInLink).toBeVisible();
    await expect(signInLink).toHaveAttribute("href", /\/login\?next=%2Fadmin%2Faudit%3Fcursor%3D20/);
    await expect(page.getByRole("link", { name: "Account recovery" })).toBeVisible();

    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: false,
          setup_required: true,
          setup_disabled: false,
        });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${ADMIN_BASE}/admin/`, { waitUntil: "networkidle" });
    await expect(page.getByRole("heading", { level: 1, name: "Owner setup required" })).toBeVisible();
    const setupLink = page.getByRole("link", { name: "First-time setup" });
    await expect(setupLink).toHaveAttribute("href", /\/setup\?next=%2Fadmin%2F/);
  });

  test("admin separates 401 Session expired from 403 step-up and exposes Sign out", async ({
    page,
  }) => {
    let loggedOut = false;
    await page.route("**/api/**", async (route) => {
      const req = route.request();
      const url = req.url();
      if (url.includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          owner_id: "00000000-0000-4000-8000-000000000001",
          display_name: "Ada Owner",
          setup_completed: true,
          step_up_active: true,
          step_up_expires_at: new Date(Date.now() + 10 * 60_000).toISOString(),
          theme_preference: "dark",
          settings: {},
          session_id: "sess-1",
          authenticated: true,
        });
      }
      if (url.includes("/api/v1/admin/health")) {
        return jsonRespond(
          route,
          { error: { code: "unauthorized", message: "expired_session" } },
          401,
        );
      }
      if (url.includes("/api/v1/auth/logout") && req.method() === "POST") {
        loggedOut = true;
        return jsonRespond(route, { status: "logged_out" });
      }
      return jsonRespond(route, { components: [] });
    });

    await page.goto(`${ADMIN_BASE}/admin/health`, { waitUntil: "networkidle" });
    await expect(page.getByRole("heading", { name: "Session expired" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Sign in with passkey" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Verify with passkey" })).toHaveCount(0);

    const vw = page.viewportSize()?.width ?? 1280;
    if (vw < 1024) {
      await page.getByRole("button", { name: "Open admin navigation" }).click();
      const drawer = page.getByRole("dialog");
      await expect(drawer.getByText("Ada Owner")).toBeVisible();
      await drawer.getByRole("button", { name: "Sign out" }).click();
    } else {
      await expect(page.locator("aside").getByText("Ada Owner")).toBeVisible();
      await page.locator("aside").getByRole("button", { name: "Sign out" }).click();
    }
    await expect.poll(() => loggedOut).toBe(true);
  });

  test("public login, setup enhancements, and user rebind/admin navigation work cleanly", async ({
    page,
  }) => {
    await page.route("**/api/**", async (route) => {
      const url = route.request().url();
      if (url.includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          owner_id: "00000000-0000-4000-8000-000000000001",
          display_name: "Ada Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          settings: {},
          session_id: "sess-1",
          authenticated: true,
        });
      }
      if (url.includes("/api/v1/auth/credentials")) {
        return jsonRespond(route, { credentials: [] });
      }
      if (url.includes("/api/v1/auth/sessions")) {
        return jsonRespond(route, { sessions: [] });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${PUBLIC_BASE}/login?reason=expired&next=%2Fadmin%2Faudit`, {
      waitUntil: "networkidle",
    });
    await expect(page.getByText("Session expired", { exact: true })).toBeVisible();
    await expect(page.getByText(/Already signed in as/i)).toBeVisible();
    await expect(page.getByRole("button", { name: "Continue with passkey" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Continue to Admin console" })).toHaveAttribute(
      "href",
      /\/admin\/audit$/,
    );

    // Public theme switcher toggles theme attribute and theme-color meta tag
    await page.getByRole("button", { name: /Theme:/i }).click();
    await page.getByRole("menuitem", { name: /light/i }).click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
    await expect(page.locator('meta[name="theme-color"]')).toHaveAttribute("content", "#F1F5F9");

    // Setup token visibility toggle and optional Passkey label field
    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: false,
          setup_required: true,
          setup_disabled: false,
        });
      }
      return jsonRespond(route, {});
    });
    await page.goto(`${PUBLIC_BASE}/setup`, { waitUntil: "networkidle" });
    const tokenInput = page.getByLabel("One-time setup token");
    await expect(tokenInput).toHaveAttribute("type", "password");
    await page.getByRole("button", { name: "Show" }).click();
    await expect(tokenInput).toHaveAttribute("type", "text");
    await expect(page.getByLabel("Passkey label (optional)")).toBeVisible();

    // User security rebind prompt + More admin link
    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      const url = route.request().url();
      if (url.includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          owner_id: "00000000-0000-4000-8000-000000000001",
          display_name: "Ada Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          settings: {},
          session_id: "sess-1",
          authenticated: true,
        });
      }
      if (url.includes("/api/v1/auth/credentials")) {
        return jsonRespond(route, { credentials: [] });
      }
      if (url.includes("/api/v1/auth/sessions")) {
        return jsonRespond(route, { sessions: [] });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${USER_BASE}/app/security?rebind=1`, { waitUntil: "networkidle" });
    await expect(page.getByText("Re-bind a new passkey now")).toBeVisible();

    await page.goto(`${USER_BASE}/app/more`, { waitUntil: "networkidle" });
    await expect(page.getByRole("link", { name: /Admin console/i })).toBeVisible();
  });

  test("sign-in next round-trips /admin/audit query and hash", async ({ page }) => {
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: true,
          setup_required: false,
          setup_disabled: true,
        });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${ADMIN_BASE}/admin/audit?cursor=20#row-3`, { waitUntil: "networkidle" });
    const signIn = page.getByRole("link", { name: "Sign in with passkey" });
    await expect(signIn).toBeVisible();
    const href = await signIn.getAttribute("href");
    expect(href).toBeTruthy();
    const next = new URL(href!, page.url()).searchParams.get("next");
    expect(next).toBe("/admin/audit?cursor=20#row-3");

    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          owner_id: "00000000-0000-4000-8000-000000000001",
          display_name: "Ada Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          settings: {},
          session_id: "sess-1",
          authenticated: true,
        });
      }
      return jsonRespond(route, {});
    });

    // Preview CI serves each app on its own port (4173/4174/4175). A root-relative
    // /login link is correct for same-origin nginx, but page.goto would otherwise
    // resolve it against the Playwright baseURL (https://localhost:8443).
    await page.goto(`${PUBLIC_BASE}/login?next=${encodeURIComponent(next!)}`, {
      waitUntil: "networkidle",
    });
    const continueLink = page.getByRole("link", { name: "Continue to Admin console" });
    await expect(continueLink).toBeVisible();
    const destination = new URL((await continueLink.getAttribute("href"))!, PUBLIC_BASE);
    expect(destination.pathname).toBe("/admin/audit");
    expect(destination.search).toBe("?cursor=20");
    expect(destination.hash).toBe("#row-3");

    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: true,
          setup_required: false,
          setup_disabled: true,
        });
      }
      return jsonRespond(route, {});
    });
    await page.goto(`${USER_BASE}/app/security?rebind=1#keys`, { waitUntil: "networkidle" });
    const userNext = new URL(
      (await page.getByRole("link", { name: "Passkey sign-in" }).getAttribute("href"))!,
      USER_BASE,
    ).searchParams.get("next");
    expect(userNext).toBe("/app/security?rebind=1#keys");
  });

  test("login classifies /admin query and hash targets as the admin console", async ({ page }) => {
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          owner_id: "00000000-0000-4000-8000-000000000001",
          display_name: "Ada Owner",
          setup_completed: true,
          step_up_active: false,
          theme_preference: "dark",
          settings: {},
          session_id: "sess-1",
          authenticated: true,
        });
      }
      return jsonRespond(route, {});
    });

    for (const next of ["/admin?filter=x#row-3", "/admin#row-3"]) {
      await page.goto(`${PUBLIC_BASE}/login?next=${encodeURIComponent(next)}`, {
        waitUntil: "networkidle",
      });
      const adminLink = page.getByRole("link", { name: "Continue to Admin console" });
      await expect(adminLink).toBeVisible();
      await expect(page.getByRole("link", { name: "Open command center" })).toHaveCount(0);
      const destination = new URL((await adminLink.getAttribute("href"))!, PUBLIC_BASE);
      expect(destination.pathname === "/admin" || destination.pathname === "/admin/").toBe(true);
      if (next.includes("?")) expect(destination.search).toBe("?filter=x");
      expect(destination.hash).toBe("#row-3");
    }
  });

  test("public home shows first-time setup only when setup is known to be incomplete", async ({
    page,
  }) => {
    let releaseMe: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      releaseMe = resolve;
    });
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        await gate;
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: false,
          setup_required: true,
          setup_disabled: false,
        });
      }
      return jsonRespond(route, {});
    });

    await page.goto(`${PUBLIC_BASE}/`, { waitUntil: "domcontentloaded" });
    await expect(page.getByText("Checking session…")).toBeVisible();
    await expect(page.getByRole("link", { name: "First-time setup" })).toHaveCount(0);
    releaseMe();
    await expect(page.getByRole("link", { name: "First-time setup" })).toBeVisible();

    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, { error: { code: "unavailable", message: "down" } }, 503);
      }
      return jsonRespond(route, {});
    });
    await page.goto(`${PUBLIC_BASE}/`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
    await expect(page.getByRole("link", { name: "First-time setup" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Admin console" })).toHaveCount(0);

    await page.unroute("**/api/**");
    await page.route("**/api/**", async (route) => {
      if (route.request().url().includes("/api/v1/auth/me")) {
        return jsonRespond(route, {
          authenticated: false,
          setup_completed: true,
          setup_required: false,
          setup_disabled: true,
        });
      }
      return jsonRespond(route, {});
    });
    await page.goto(`${PUBLIC_BASE}/`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("link", { name: "First-time setup" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Admin console" })).toBeVisible();
    await expect(page.getByText("Bootstrap sealed")).toBeVisible();
  });
});
