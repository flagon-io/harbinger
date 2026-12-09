import { expect, test } from "@playwright/test";

import { Keyboard, focused } from "../lib/keyboard.ts";
import { workspace } from "../lib/pages.ts";
import { memberState, origins } from "../lib/servers.ts";

// The paths someone takes without a mouse, on a desktop's width: the skip link, the site's header signed out and in,
// signing in, a dialog and a workspace's sidebar. Every step checks that what focus left showed it had it.
test.use({ viewport: { width: 1280, height: 800 }, reducedMotion: "reduce" });

const named = (name: string | RegExp) => (f: { name: string }) =>
  typeof name === "string" ? f.name === name : name.test(f.name);

test.describe("signed out", () => {
  for (const [app, path] of [
    ["www", "/"],
    ["docs", "/"],
  ] as const) {
    test(`the skip link comes first on ${app}, shows, and skips to the content`, async ({ page }) => {
      await page.goto(origins[app] + path);
      const keys = new Keyboard(page);
      expect((await keys.press("Tab"))?.name).toBe("Skip to content");
      const link = page.getByRole("link", { name: "Skip to content" });
      await expect(link).toBeInViewport();
      expect((await link.boundingBox())?.width ?? 0).toBeGreaterThan(40);
      await page.keyboard.press("Enter");
      await expect(page).toHaveURL(/#content$/);
      await keys.press("Tab");
      expect(await page.evaluate(() => document.getElementById("content")?.contains(document.activeElement))).toBe(
        true,
      );
    });
  }

  test("the site's header, in order, each showing focus", async ({ page }) => {
    await page.goto(`${origins.www}/pricing`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Sign up"));
    const names = seen.map((f) => f.name);
    expect(names[0]).toBe("Skip to content");
    expect(names[1], "the wordmark, home, has a name").toBeTruthy();
    const order = ["Product", "Pricing", "Docs", "Sign in", "Sign up"];
    expect(names.filter((n) => order.includes(n))).toEqual(order);
    // The theme, after signing up.
    const theme = await keys.press("Tab");
    expect(theme?.name).toMatch(/theme/i);
    await keys.checkCurrent();
  });

  test("signing in, by keyboard alone", async ({ page }) => {
    await page.goto(`${origins.www}/login`);
    const keys = new Keyboard(page);
    await keys.tabTo(named("Email address"), 20);
    // Another seeded member than the scan's, so the two never share the API's limit on tries for one address.
    await page.keyboard.type("jordan@harbinger.test");
    await keys.tabTo(named("Password"), 4);
    await page.keyboard.type("jordan-seeded-harbinger");
    await page.keyboard.press("Enter");
    await page.waitForURL(`${origins.www}/${workspace}`);
  });
});

test.describe("signed in", () => {
  test.use({ storageState: memberState });

  test("the skip link skips to a settings page's content", async ({ page }) => {
    await page.goto(`${origins.www}/settings`);
    const keys = new Keyboard(page);
    expect((await keys.press("Tab"))?.name).toBe("Skip to content");
    await page.keyboard.press("Enter");
    await keys.press("Tab");
    expect(await page.evaluate(() => document.getElementById("content")?.contains(document.activeElement))).toBe(true);
  });

  test("the site's header opens the account menu, and Escape gives focus back", async ({ page }) => {
    await page.goto(`${origins.www}/pricing`);
    const keys = new Keyboard(page);
    await keys.tabTo(named(/^Account/));
    await keys.checkCurrent();
    await page.keyboard.press("Enter");
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();
    await expect.poll(async () => (await focused(page))?.role).toMatch(/^menu/);
    const first = await focused(page);
    const next = await keys.press("ArrowDown");
    expect(next?.role).toBe("menuitem");
    expect(next?.name).not.toBe(first?.name);
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    expect((await focused(page))?.name).toMatch(/^Account/);
  });

  test("a dialog takes focus, keeps it, closes on Escape and gives it back", async ({ page }) => {
    await page.goto(`${origins.www}/settings/emails`);
    const keys = new Keyboard(page);
    await keys.tabTo(named("Add an address"));
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    // Into its first field.
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Email" });
    for (const key of ["Tab", "Tab", "Tab", "Tab", "Tab", "Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab"]) {
      const f = await keys.press(key);
      expect(f?.inDialog, `${key} kept focus in the dialog`).toBe(true);
    }
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect.poll(async () => (await focused(page))?.name).toBe("Add an address");
  });

  test("a workspace's sidebar, collapsed and expanded, by keyboard", async ({ page }) => {
    await page.goto(`${origins.www}/${workspace}`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Collapse sidebar"));
    expect(seen.length, "the sidebar's links come before its collapse button").toBeGreaterThan(2);
    const sidebar = page.locator("[data-slot=sidebar][data-state]").first();
    await expect(sidebar).toHaveAttribute("data-state", "expanded");

    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "collapsed");
    expect((await focused(page))?.name, "focus stays on the button").toBe("Expand sidebar");
    // Collapsed to icons, each still says what it is and shows focus.
    const back = await keys.tabTo(named("Skip to content"), 40, "Shift+Tab");
    for (const f of back) expect(f.name, `a ${f.tag} with no name, collapsed`).toBeTruthy();

    await keys.tabTo(named("Expand sidebar"));
    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "expanded");
    expect((await focused(page))?.name).toBe("Collapse sidebar");
  });
});
