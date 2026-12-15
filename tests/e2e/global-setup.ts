import { execFileSync } from "node:child_process";
import { chromium, type FullConfig } from "@playwright/test";
import { ensureAuthDir, ensureOwnerSession, ownerStatePath } from "./helpers/owner-session";

function resetOwnerRows(): void {
  const admin = process.env.GEO_E2E_ADMIN_URL;
  if (!admin) return;
  execFileSync(
    "psql",
    [admin, "-v", "ON_ERROR_STOP=1", "-c", "TRUNCATE owners CASCADE"],
    { stdio: "inherit" },
  );
}

export default async function globalSetup(_config: FullConfig): Promise<void> {
  if (!process.env.GEO_E2E_LIVE) return;
  // Preview-only CI has no Postgres. Write an empty session file so specs that
  // load storage state still start; they use the in-page API fixture.
  if (!process.env.GEO_E2E_ADMIN_URL || !process.env.GEO_OWNER_BOOTSTRAP_TOKEN) {
    ensureAuthDir();
    const { writeFileSync } = await import("node:fs");
    writeFileSync(ownerStatePath, JSON.stringify({ cookies: [], origins: [] }));
    return;
  }
  resetOwnerRows();
  // Same default host as the specs. A cookie saved for localhost is not sent to 127.0.0.1.
  const userBase = process.env.GEO_USER_URL ?? "http://127.0.0.1:5174";
  const bootstrap = process.env.GEO_OWNER_BOOTSTRAP_TOKEN ?? "";
  if (!bootstrap) {
    throw new Error("GEO_E2E_LIVE requires GEO_OWNER_BOOTSTRAP_TOKEN for the fresh owner database");
  }

  const browser = await chromium.launch();
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${userBase}/app`, { waitUntil: "domcontentloaded" });
  await ensureOwnerSession(page, bootstrap);
  ensureAuthDir();
  await context.storageState({ path: ownerStatePath });
  await browser.close();
}
