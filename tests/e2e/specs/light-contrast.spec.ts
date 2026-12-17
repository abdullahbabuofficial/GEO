import { test, expect, type Locator, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const PUBLIC_BASE = process.env.GEO_PUBLIC_URL ?? "http://127.0.0.1:5173";
const WIDTHS = [360, 768, 1280];

const LIGHT_TEXT = {
  "--accent": "rgb(3, 105, 161)",
  "--on-accent": "rgb(248, 250, 252)",
  "--accent-2": "rgb(15, 118, 110)",
  "--success": "rgb(6, 95, 70)",
  "--warning": "rgb(146, 64, 14)",
  "--critical": "rgb(159, 18, 57)",
} as const;

const DARK_TEXT = {
  "--accent": "rgb(56, 189, 248)",
  "--on-accent": "rgb(8, 13, 24)",
  "--accent-2": "rgb(20, 184, 166)",
  "--success": "rgb(52, 211, 153)",
  "--warning": "rgb(251, 191, 36)",
  "--critical": "rgb(251, 113, 133)",
} as const;

test.use({ serviceWorkers: "block" });

function outlineAlpha(color: string): number {
  const match = color.match(/rgba?\(([^)]+)\)/);
  if (!match) return color === "transparent" ? 0 : 1;
  const parts = match[1].split(",").map((part) => part.trim());
  if (parts.length < 4) return 1;
  const alpha = Number(parts[3]);
  return Number.isFinite(alpha) ? alpha : 1;
}

async function applyTheme(page: Page, theme: "light" | "dark") {
  await page.addInitScript((mode) => {
    localStorage.setItem("geo-theme", mode);
  }, theme);
}

async function openThemed(page: Page, path: string, theme: "light" | "dark") {
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: theme });
  await applyTheme(page, theme);
  await page.goto(`${PUBLIC_BASE}${path}`);
  await page.waitForFunction((mode) => document.documentElement.dataset.theme === mode, theme);
}

async function expectTokens(page: Page, tokens: Record<string, string>) {
  const resolved = await page.evaluate((names) => {
    const out: Record<string, string> = {};
    for (const name of names) {
      const probe = document.createElement("span");
      probe.style.color = `var(${name})`;
      document.body.appendChild(probe);
      out[name] = getComputedStyle(probe).color;
      probe.remove();
    }
    return out;
  }, Object.keys(tokens));
  expect(resolved).toEqual(tokens);
}

async function paint(locator: Locator) {
  return locator.evaluate((el) => {
    const cs = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    return {
      color: cs.color,
      background: cs.backgroundColor,
      height: box.height,
    };
  });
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
  return style.color;
}

async function tabTo(page: Page, pattern: RegExp) {
  for (let i = 0; i < 40; i += 1) {
    await page.keyboard.press("Tab");
    const hit = await page.evaluate((source) => {
      const el = document.activeElement;
      if (!(el instanceof HTMLElement) || !el.matches(":focus-visible")) return false;
      const name = (el.getAttribute("aria-label") || el.innerText || "").replace(/\s+/g, " ").trim();
      return new RegExp(source, "i").test(name);
    }, pattern.source);
    if (hit) return;
  }
  throw new Error(`Tab did not reach ${pattern}`);
}

async function expectAxeClean(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
    .analyze();
  const contrast = results.violations.filter((violation) => violation.id === "color-contrast");
  const severe = results.violations.filter((violation) =>
    ["critical", "serious"].includes(violation.impact ?? ""),
  );
  expect(contrast, JSON.stringify(contrast, null, 2)).toEqual([]);
  expect(severe, JSON.stringify(severe, null, 2)).toEqual([]);
}

test.describe("UXP-06 light contrast", () => {
  test.beforeEach(async ({ page }) => {
    const width = page.viewportSize()?.width ?? 0;
    test.skip(!WIDTHS.includes(width), "UXP-06 runs at 360, 768, and 1280");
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

  test("light axe on /", async ({ page }) => {
    await openThemed(page, "/", "light");
    await expectTokens(page, LIGHT_TEXT);
    const signIn = page.getByRole("link", { name: "Sign in" });
    await expect(signIn).toBeVisible();
    await expect.poll(async () => (await paint(signIn)).color).toBe(LIGHT_TEXT["--on-accent"]);
    const colors = await paint(signIn);
    expect(colors.background).toBe(LIGHT_TEXT["--accent"]);
    expect(colors.height).toBeGreaterThanOrEqual(44);
    const eyebrow = page.getByText("GEO Sentinel", { exact: true });
    expect(await eyebrow.evaluate((el) => getComputedStyle(el).color)).toBe(LIGHT_TEXT["--accent"]);
    await expectAxeClean(page);
  });

  test("light axe on /login", async ({ page }) => {
    await openThemed(page, "/login", "light");
    await expectTokens(page, LIGHT_TEXT);
    const passkey = page.getByRole("button", { name: "Continue with passkey" });
    await expect(passkey).toBeVisible();
    await expect.poll(async () => (await paint(passkey)).color).toBe(LIGHT_TEXT["--on-accent"]);
    const colors = await paint(passkey);
    expect(colors.background).toBe(LIGHT_TEXT["--accent"]);
    expect(colors.height).toBeGreaterThanOrEqual(44);
    const recovery = page.getByRole("link", { name: "Account recovery" });
    expect(await recovery.evaluate((el) => getComputedStyle(el).color)).toBe(LIGHT_TEXT["--accent"]);

    await tabTo(page, /^Continue with passkey$/);
    const outline = await expectVisibleOutline(passkey);
    expect(outline).toBe(LIGHT_TEXT["--accent"]);

    await page.locator("h1").click();
    await passkey.click({ noWaitAfter: true });
    await expect
      .poll(() =>
        page.evaluate(() =>
          [...document.querySelectorAll("button, a")].some((el) => el.matches(":focus-visible")),
        ),
      )
      .toBe(false);

    await expectAxeClean(page);
  });

  test("dark axe on /login keeps the accent label pair", async ({ page }) => {
    await openThemed(page, "/login", "dark");
    await expectTokens(page, DARK_TEXT);
    const passkey = page.getByRole("button", { name: "Continue with passkey" });
    await expect(passkey).toBeVisible();
    const colors = await paint(passkey);
    expect(colors.color).toBe(DARK_TEXT["--on-accent"]);
    expect(colors.background).toBe(DARK_TEXT["--accent"]);
    expect(colors.height).toBeGreaterThanOrEqual(44);

    await tabTo(page, /^Continue with passkey$/);
    const outline = await expectVisibleOutline(passkey);
    expect(outline).toBe(DARK_TEXT["--accent"]);

    await expectAxeClean(page);
  });
});
