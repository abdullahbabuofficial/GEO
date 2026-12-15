import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";

const routes = ["/app", "/app/map", "/app/devices", "/app/places", "/app/more"];

test.describe("axe accessibility smoke", () => {
  for (const path of routes) {
    test(`no critical/serious violations on ${path}`, async ({ page }) => {
      test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");
      await page.goto(`${USER_BASE}${path}`, { waitUntil: "domcontentloaded" });
      // Auth barriers and route shells can navigate once after first paint.
      // Analyze only after that settles so axe does not run mid-navigation.
      await page.waitForLoadState("networkidle");
      await expect(page.locator("body")).toBeVisible();
      const results = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
        .analyze();
      const severe = results.violations.filter((v) =>
        ["critical", "serious"].includes(v.impact ?? ""),
      );
      expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
    });
  }
});
