import { test, expect, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";

const signedIn = {
  owner_id: "00000000-0000-4000-8000-000000000001",
  display_name: "Owner",
  setup_completed: true,
  step_up_active: false,
  theme_preference: "dark",
  authenticated: true,
};

type Box = { x: number; y: number; width: number; height: number };

function overlaps(a: Box, b: Box): boolean {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;
}

function expectInsideViewport(box: Box, viewport: { width: number; height: number } | null) {
  expect(viewport).toBeTruthy();
  expect(box.width).toBeGreaterThan(0);
  expect(box.height).toBeGreaterThan(0);
  expect(box.y).toBeGreaterThanOrEqual(-1);
  expect(box.y + box.height).toBeLessThanOrEqual((viewport?.height ?? 0) + 1);
}

async function stubSignedInApi(page: Page) {
  await page.route("**/api/**", async (route) => {
    const url = route.request().url();
    const method = route.request().method();
    if (url.includes("/api/v1/auth/me")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(signedIn),
      });
      return;
    }
    if (url.includes("/api/v1/locations/live")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ points: [] }),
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
}

async function layoutBox(page: Page, selector: string): Promise<Box | null> {
  return page.evaluate((sel) => {
    const el = document.querySelector(sel);
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    return { x: rect.x, y: rect.y, width: rect.width, height: rect.height };
  }, selector);
}

async function actionBox(page: Page, name: string): Promise<Box> {
  const box = await page.evaluate((label) => {
    const button = [...document.querySelectorAll("button")].find(
      (el) => el.textContent?.replace(/\s+/g, " ").trim() === label,
    );
    if (!button) return null;
    const rect = button.getBoundingClientRect();
    return { x: rect.x, y: rect.y, width: rect.width, height: rect.height };
  }, name);
  expect(box, `${name} has a layout box`).toBeTruthy();
  return box as Box;
}

test.describe("empty map actions", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with the user app running");

  test.beforeEach(async ({ page }) => {
    await stubSignedInApi(page);
  });

  test("keeps Start live reachable and dismisses Devices with Escape", async ({ page }, testInfo) => {
    await page.goto(`${USER_BASE}/app/map`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("group", { name: "Demo view state" })).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "No live positions" })).toBeVisible();
    const start = page.getByRole("button", { name: "Start live" });
    await expect(start).toBeVisible();
    await expect(page.getByRole("link", { name: "Enroll a device" })).toBeVisible();
    const legend = await layoutBox(page, '[aria-label="Map legend"]');
    expect(legend, "map legend has a layout box").toBeTruthy();
    expectInsideViewport(legend as Box, page.viewportSize());

    const tools = page.getByRole("group", { name: "Map controls" });
    for (const name of ["Zoom in", "Zoom out", "Recenter"]) {
      const button = tools.getByRole("button", { name });
      await expect(button).toBeVisible();
      await button.focus();
      await expect(button).toBeFocused();
    }

    await page.getByRole("button", { name: "Devices" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Close" })).toBeVisible();

    const sheet = await layoutBox(page, '[role="dialog"]');
    expect(sheet, "devices sheet has a layout box").toBeTruthy();
    for (const name of ["Start live", "Pause", "Record trip", "Stop"]) {
      const action = await actionBox(page, name);
      expect(overlaps(action, sheet as Box), `${name} is covered by the devices sheet`).toBe(false);
    }

    const close = await actionBox(page, "Close");
    expectInsideViewport(close, page.viewportSize());

    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();

    if (["mobile-360", "tablet-768", "laptop-1280"].includes(testInfo.project.name)) {
      await page.screenshot({
        path: testInfo.outputPath(`empty-map-${testInfo.project.name}.png`),
      });
    }
  });

  test("a Close button dismisses the devices sheet", async ({ page }) => {
    await page.goto(`${USER_BASE}/app/map`, { waitUntil: "domcontentloaded" });
    await page.getByRole("button", { name: "Devices" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Close" }).click();
    await expect(dialog).toBeHidden();
  });

  test("starting a recording shows Recording trip", async ({ page }) => {
    await page.goto(`${USER_BASE}/app/map`, { waitUntil: "domcontentloaded" });
    await page.getByRole("button", { name: "Record trip" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Recording trip" })).toBeVisible();
  });

  test("permission denied copy stays on the empty map", async ({ page }) => {
    await page.addInitScript(() => {
      const status = {
        state: "denied" as PermissionState,
        onchange: null as (() => void) | null,
        addEventListener() {},
        removeEventListener() {},
      };
      Object.defineProperty(navigator, "permissions", {
        configurable: true,
        value: {
          query: async (desc: { name: string }) =>
            desc.name === "geolocation" ? status : { ...status, state: "prompt" },
        },
      });
    });
    await page.goto(`${USER_BASE}/app/map`, { waitUntil: "domcontentloaded" });
    await expect(page.getByText("Permission denied — enable location for this site.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Start live" })).toBeVisible();
  });

  test("demo switcher stays available for design QA", async ({ page }) => {
    await page.goto(`${USER_BASE}/app/map?demo=1`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("group", { name: "Demo view state" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Start live" })).toBeVisible();
  });

  test("axe on the signed-in empty map", async ({ page }) => {
    await page.goto(`${USER_BASE}/app/map`, { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "No live positions" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Start live" })).toBeVisible();
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
      .analyze();
    const severe = results.violations.filter((v) => ["critical", "serious"].includes(v.impact ?? ""));
    expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
  });
});
