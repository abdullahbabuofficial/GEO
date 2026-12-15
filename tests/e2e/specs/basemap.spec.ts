import { test, expect, type Page } from "@playwright/test";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";

const signedIn = {
  owner_id: "00000000-0000-4000-8000-000000000001",
  display_name: "Owner",
  setup_completed: true,
  step_up_active: false,
  theme_preference: "dark",
  authenticated: true,
};

function originOf(url: string): string {
  return new URL(url).origin;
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

function trackForeignRequests(page: Page, origin: string) {
  const foreign: string[] = [];
  page.on("request", (req) => {
    const raw = req.url();
    if (raw.startsWith("blob:") || raw.startsWith("data:")) return;
    let parsed: URL;
    try {
      parsed = new URL(raw);
    } catch {
      foreign.push(raw);
      return;
    }
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return;
    if (parsed.origin !== origin) foreign.push(raw);
  });
  return foreign;
}

test.describe("on-origin basemap", () => {
  test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with the user app running");

  test.beforeEach(async ({ page }) => {
    await stubSignedInApi(page);
  });

  for (const path of ["/app/places/new", "/app/map", "/app/map?state=active"]) {
    test(`requests stay on the page origin for ${path}`, async ({ page }) => {
      const origin = originOf(USER_BASE);
      const foreign = trackForeignRequests(page, origin);
      await page.goto(`${USER_BASE}${path}`, { waitUntil: "domcontentloaded" });
      if (path === "/app/map") {
        await expect(page.getByText("No live positions")).toBeVisible();
      } else if (path.includes("state=active")) {
        await expect(page.locator(".maplibregl-canvas")).toBeVisible();
      } else {
        await expect(page.getByRole("heading", { name: "New place" })).toBeVisible();
        await expect(page.locator(".maplibregl-canvas")).toBeVisible();
      }
      await page.waitForTimeout(500);
      const osm = foreign.filter((url) => url.includes("tile.openstreetmap.org"));
      expect(osm, osm.join("\n")).toEqual([]);
      expect(foreign, foreign.join("\n")).toEqual([]);
    });
  }

  test("place editor does not prefill a San Francisco center", async ({ page }) => {
    await page.goto(`${USER_BASE}/app/places/new`, { waitUntil: "domcontentloaded" });
    const center = page.getByLabel("Center coordinates");
    await expect(center).toBeVisible();
    await expect(center).toHaveValue("");
    await expect(center).toHaveAttribute("placeholder", "latitude, longitude");
    await expect(page.getByText("37.7749")).toHaveCount(0);
    await expect(page.getByText("-122.4194")).toHaveCount(0);
  });

  test("save is disabled while create is in flight", async ({ page }) => {
    let posts = 0;
    await page.route("**/api/v1/geofences", async (route) => {
      if (route.request().method() !== "POST") {
        await route.fallback();
        return;
      }
      posts += 1;
      await new Promise((resolve) => setTimeout(resolve, 600));
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({
          id: "11111111-1111-4111-8111-111111111111",
          name: "Home",
        }),
      });
    });

    await page.goto(`${USER_BASE}/app/places/new`, { waitUntil: "domcontentloaded" });
    await page.getByLabel("Center coordinates").fill("1.5, 2.5");
    const save = page.getByRole("button", { name: /Save place|Saving…/ });
    await expect(save).toBeEnabled();
    await save.dblclick();
    await expect(save).toBeDisabled();
    await expect(save).toHaveText("Saving…");
    await expect.poll(() => posts, { timeout: 5_000 }).toBe(1);
  });
});
