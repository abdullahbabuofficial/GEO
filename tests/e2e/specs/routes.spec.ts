import { test, expect } from "@playwright/test";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const ADMIN_BASE = process.env.GEO_ADMIN_URL ?? "http://127.0.0.1:5175";

const userRoutes = [
  "/app/",
  "/app/map",
  "/app/devices",
  "/app/enroll",
  "/app/places",
  "/app/places/new",
  "/app/alerts",
  "/app/trust",
  "/app/trips",
  "/app/notifications",
  "/app/settings",
  "/app/privacy",
  "/app/security",
  "/app/more",
];

const publicRoutes = ["/", "/setup", "/login", "/recovery", "/offline"];

const adminRoutes = [
  "/admin/step-up",
  "/admin/",
  "/admin/health",
  "/admin/carriers",
  "/admin/subscriptions",
  "/admin/events",
  "/admin/metrics",
  "/admin/audit",
  "/admin/backups",
  "/admin/config",
];

test.describe("public routes", () => {
  for (const path of publicRoutes) {
    test(`renders ${path}`, async ({ page }) => {
      test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");
      const res = await page.goto(`${PUBLIC_BASE}${path}`);
      expect(res?.ok() || res?.status() === 200).toBeTruthy();
      await expect(page.locator("body")).toBeVisible();
      const box = await page.locator("body").boundingBox();
      expect(box?.width ?? 0).toBeLessThanOrEqual((page.viewportSize()?.width ?? 0) + 1);
    });
  }
});

test.describe("user routes", () => {
  for (const path of userRoutes) {
    test(`renders ${path}`, async ({ page }) => {
      test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");
      await page.goto(`${USER_BASE}${path}`);
      await expect(page.getByText("GEO Sentinel").first()).toBeVisible();
    });
  }
});

test.describe("admin routes", () => {
  for (const path of adminRoutes) {
    test(`renders ${path}`, async ({ page }) => {
      test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");
      await page.goto(`${ADMIN_BASE}${path}`);
      await expect(page.locator("body")).toBeVisible();
    });
  }
});
