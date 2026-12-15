import { test, expect } from "@playwright/test";

// Placeholder until apps/public ships a real setup/login surface.
test.describe("smoke scaffold", () => {
  test("viewport project is configured", async ({ page }, testInfo) => {
    const vp = page.viewportSize();
    expect(vp).not.toBeNull();
    expect([320, 360, 375, 768, 1280, 1920]).toContain(vp!.width);
    testInfo.annotations.push({
      type: "viewport",
      description: `${vp!.width}x${vp!.height}`,
    });
  });
});
