import { test, expect, type Locator, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const USER_BASE = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const FOCUS_WIDTHS = [360, 768, 1280];

test.use({ serviceWorkers: "block" });

function outlineAlpha(color: string): number {
  const match = color.match(/rgba?\(([^)]+)\)/);
  if (!match) return color === "transparent" ? 0 : 1;
  const parts = match[1].split(",").map((part) => part.trim());
  if (parts.length < 4) return 1;
  const alpha = Number(parts[3]);
  return Number.isFinite(alpha) ? alpha : 1;
}

async function expectVisibleOutline(locator: Locator) {
  const style = await locator.evaluate((el) => {
    const cs = getComputedStyle(el);
    return {
      color: cs.outlineColor,
      width: cs.outlineWidth,
      style: cs.outlineStyle,
      focusVisible: el.matches(":focus-visible"),
    };
  });
  expect(style.focusVisible, JSON.stringify(style)).toBe(true);
  expect(style.style, JSON.stringify(style)).toBe("solid");
  expect(parseFloat(style.width), JSON.stringify(style)).toBeGreaterThanOrEqual(2);
  expect(outlineAlpha(style.color), JSON.stringify(style)).toBeGreaterThan(0);
}

async function tabTo(page: Page, pattern: RegExp) {
  for (let i = 0; i < 40; i += 1) {
    await page.keyboard.press("Tab");
    const hit = await page.evaluate((source) => {
      const el = document.activeElement;
      if (!(el instanceof HTMLElement) || !el.matches(":focus-visible")) return false;
      const fromLabels =
        "labels" in el
          ? [...(el.labels as NodeListOf<HTMLLabelElement>)].map((label) => label.innerText).join(" ")
          : "";
      const name = (el.getAttribute("aria-label") || fromLabels || el.innerText || "")
        .replace(/\s+/g, " ")
        .trim();
      return new RegExp(source, "i").test(name);
    }, pattern.source);
    if (hit) return;
  }
  throw new Error(`Tab did not reach ${pattern}`);
}

async function expectNoSevereAxe(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
    .analyze();
  const severe = results.violations.filter((violation) =>
    ["critical", "serious"].includes(violation.impact ?? ""),
  );
  expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
}

// GEO_E2E_FOCUS_FIXTURE=1 renders the signed-in shell when core-api is down.
// A soak run leaves this unset and uses the real session.
async function installSessionFixture(page: Page) {
  const me = {
    owner_id: "owner-e2e",
    display_name: "Owner",
    setup_completed: true,
    step_up_active: false,
    theme_preference: "dark",
    settings: { alert_email: "owner@example.com", quiet_hours: false },
    authenticated: true,
  };
  await page.route("**/api/v1/**", async (route) => {
    const url = route.request().url();
    if (url.includes("/auth/me")) {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(me),
      });
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ ok: true }),
    });
  });
}

test.describe("UXP-05 focus rings", () => {
  test.beforeEach(async ({ page }) => {
    const width = page.viewportSize()?.width ?? 0;
    test.skip(!FOCUS_WIDTHS.includes(width), "UXP-05 runs at 360, 768, and 1280");
    test.skip(!process.env.GEO_E2E_LIVE, "Set GEO_E2E_LIVE=1 with apps running");
    await page.addInitScript(() => {
      const credentials = navigator.credentials;
      if (!credentials?.get) return;
      const original = credentials.get.bind(credentials);
      credentials.get = async (options) => {
        if (options && "publicKey" in options) {
          throw new DOMException("Not allowed", "NotAllowedError");
        }
        return original(options);
      };
    });
  });

  test("keyboard outline on Continue with passkey", async ({ page }) => {
    await page.goto(`${PUBLIC_BASE}/login`);
    const passkey = page.getByRole("button", { name: "Continue with passkey" });
    await expect(passkey).toBeVisible();
    await tabTo(page, /^Continue with passkey$/);
    await expectVisibleOutline(passkey);
    const box = await passkey.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);

    await expectNoSevereAxe(page);

    await passkey.click({ noWaitAfter: true });
    await expect
      .poll(() =>
        page.evaluate(() =>
          [...document.querySelectorAll("button")].some((el) => el.matches(":focus-visible")),
        ),
      )
      .toBe(false);
  });

  test("keyboard outline on Theme, Save, and Switch", async ({ page }) => {
    if (process.env.GEO_E2E_FOCUS_FIXTURE === "1") {
      await installSessionFixture(page);
    }
    await page.goto(`${USER_BASE}/app/settings`);
    const theme = page.getByRole("button", { name: /^Theme/ });
    const signedOut = page.getByRole("heading", { name: /Sign in required|Session check failed/ });
    // Theme renders only after /auth/me settles. Wait for that, then skip a signed-out page.
    await expect(theme.or(signedOut)).toBeVisible({ timeout: 15_000 });
    test.skip(
      await signedOut.isVisible(),
      "Settings focus needs a signed-in session. Set GEO_E2E_FOCUS_FIXTURE=1 to render the shell without one.",
    );

    await tabTo(page, /^Theme/);
    await expectVisibleOutline(theme);

    const quiet = page.getByRole("switch", { name: /Quiet hours/i });
    await tabTo(page, /Quiet hours/i);
    await expectVisibleOutline(quiet);
    const switchBox = await quiet.boundingBox();
    expect(switchBox?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(switchBox?.height ?? 0).toBeGreaterThanOrEqual(44);

    await page.getByRole("textbox", { name: /Display name/i }).fill("Owner A");
    await tabTo(page, /^Save$/);
    await expectVisibleOutline(page.getByRole("button", { name: "Save" }));

    await quiet.click();
    await expect
      .poll(async () => quiet.evaluate((el) => el.matches(":focus-visible")))
      .toBe(false);

    await expectNoSevereAxe(page);
  });
});
