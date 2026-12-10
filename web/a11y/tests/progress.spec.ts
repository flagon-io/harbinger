import { expect, type Locator, type Page, test } from "@playwright/test";

import { workspace } from "../lib/pages.ts";
import { memberState, origins } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// The bar along the window's top while a page changes (@harbinger/ui's NavigationProgress), on every app: a
// navigation slow enough to show it does, and it clears once the page has come; one to a part of the same page never
// shows it. It's decoration, hidden from assistive technology, with nothing to focus.
test.use({ viewport: { width: 1280, height: 800 } });

const bar = (page: Page) => page.locator('[data-slot="navigation-progress"]');
const fill = (page: Page) => bar(page).locator("div");

/**
 * Makes every navigation slow, as a slow network would, so it runs long enough to show the bar: the server here
 * answers faster than the bar's moment's wait. Links' prefetches fail, so nothing is there before the click, and the
 * request a navigation makes for its page is held a while. Set before the page loads, as its links prefetch at once.
 */
async function slowly(page: Page) {
  await page.route(
    (url) => url.searchParams.has("_rsc"),
    async (route) => {
      if (route.request().headers()["next-router-prefetch"]) return route.abort();
      await new Promise((resolve) => setTimeout(resolve, 1_500));
      await route.fallback();
    },
  );
}

/** Every state the bar takes from now on, kept on the page. */
async function watch(page: Page) {
  await bar(page).evaluate((el) => {
    const seen: string[] = [];
    (window as unknown as { barStates: string[] }).barStates = seen;
    new MutationObserver(() => seen.push(el.dataset.state ?? "")).observe(el, { attributeFilter: ["data-state"] });
  });
  return () => page.evaluate(() => (window as unknown as { barStates: string[] }).barStates);
}

async function hiddenFromAssistiveTechnology(page: Page) {
  const el = bar(page);
  await expect(el).toHaveCount(1);
  await expect(el).toHaveAttribute("aria-hidden", "true");
  await expect(el).not.toHaveAttribute("tabindex");
  expect(await el.evaluate((e) => e.querySelector("a, button, input, [tabindex]"))).toBeNull();
}

/** Opens url, slowly, follows its link, and sees the bar show while the page comes, then clear once it has. */
async function showsThenClears(page: Page, url: string, link: (page: Page) => Locator, arrived: RegExp) {
  await slowly(page);
  await visit(page, url);
  await hiddenFromAssistiveTechnology(page);
  await expect(bar(page)).toHaveAttribute("data-state", "idle");
  await expect(fill(page)).toBeHidden();
  const states = await watch(page);
  await link(page).click();
  await expect(bar(page)).toHaveAttribute("data-state", "loading");
  await expect(fill(page)).toBeVisible();
  await expect(bar(page)).toHaveCSS("opacity", "1");
  await expect(page).toHaveURL(arrived);
  await expect(bar(page)).toHaveAttribute("data-state", "idle");
  await expect(fill(page)).toBeHidden();
  expect(await states()).toEqual(["loading", "done", "fading", "idle"]);
  await hiddenFromAssistiveTechnology(page);
}

/** Opens url, slowly, follows its link, and sees the bar never show. */
async function neverShows(page: Page, url: string, link: (page: Page) => Locator, arrived: RegExp) {
  await slowly(page);
  await visit(page, url);
  const states = await watch(page);
  await link(page).click();
  await expect(page).toHaveURL(arrived);
  await page.waitForTimeout(1_000);
  expect(await states()).toEqual([]);
}

const header = (page: Page) => page.getByRole("navigation", { name: "Main" });

test.describe("signed out", () => {
  test("the site shows it while a page changes, then clears it", async ({ page }) => {
    const product = (p: Page) => header(p).getByRole("link", { name: "Product" });
    await showsThenClears(page, `${origins.www}/pricing`, product, /\/platform$/);
  });

  test("the docs show it while a page changes, then clear it", async ({ page }) => {
    const skipLink = (p: Page) => p.locator('aside nav a[href="/design-system/components/skip-link"]');
    await showsThenClears(page, `${origins.docs}/design-system/components`, skipLink, /\/skip-link$/);
  });

  test("a link to the page you're on never shows it", async ({ page }) => {
    const pricing = (p: Page) => header(p).getByRole("link", { name: "Pricing" });
    await neverShows(page, `${origins.www}/pricing`, pricing, /\/pricing$/);
  });

  test("a link to a part of the same page never shows it", async ({ page }) => {
    const part = (p: Page) => p.locator('a[href="#accessibility"]').first();
    const url = `${origins.docs}/design-system/components/navigation-progress`;
    await neverShows(page, url, part, /navigation-progress#accessibility$/);
  });

  test("with reduced motion it shows and goes, never creeping or fading", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await visit(page, `${origins.www}/pricing`);
    await expect(bar(page)).toHaveCSS("transition-property", "none");
    await expect(fill(page)).toHaveCSS("transition-property", "none");
  });
});

test.describe("signed in", () => {
  test.use({ storageState: memberState });

  test("the app shows it while a page changes, then clears it", async ({ page }) => {
    const members = (p: Page) => p.locator(`a[href="/${workspace}/members"]`).first();
    await showsThenClears(page, `${origins.app}/${workspace}`, members, new RegExp(`/${workspace}/members$`));
  });
});
