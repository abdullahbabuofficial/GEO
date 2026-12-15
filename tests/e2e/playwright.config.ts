import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import { chromium, defineConfig, devices } from "@playwright/test";

function resolveChromiumExecutable(): string | undefined {
  if (process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH) {
    return process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH;
  }
  const defaultExe = chromium.executablePath();
  if (defaultExe && existsSync(defaultExe)) {
    return undefined;
  }
  const cacheDir =
    process.env.PLAYWRIGHT_BROWSERS_PATH ||
    (defaultExe ? path.resolve(path.dirname(defaultExe), "..", "..") : "");
  if (!cacheDir || !existsSync(cacheDir)) {
    return undefined;
  }
  const candidates = readdirSync(cacheDir)
    .filter((entry) => /^chromium-\d+$/.test(entry))
    .sort()
    .reverse();
  for (const dir of candidates) {
    const exe = path.join(cacheDir, dir, "chrome-linux64", "chrome");
    if (existsSync(exe)) {
      return exe;
    }
  }
  return undefined;
}

const executablePath = resolveChromiumExecutable();

const viewports = [
  { name: "mobile-320", width: 320, height: 568 },
  { name: "mobile-360", width: 360, height: 740 },
  { name: "mobile-375", width: 375, height: 667 },
  { name: "tablet-768", width: 768, height: 1024 },
  { name: "laptop-1280", width: 1280, height: 800 },
  { name: "desktop-1920", width: 1920, height: 1080 },
] as const;

export default defineConfig({
  testDir: "./specs",
  globalSetup: "./global-setup.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: process.env.GEO_BASE_URL || "https://localhost:8443",
    ignoreHTTPSErrors: true,
    trace: "on-first-retry",
    ...(executablePath ? { launchOptions: { executablePath } } : {}),
  },
  projects: viewports.map((vp) => ({
    name: vp.name,
    use: {
      ...devices["Desktop Chrome"],
      viewport: { width: vp.width, height: vp.height },
    },
  })),
});
