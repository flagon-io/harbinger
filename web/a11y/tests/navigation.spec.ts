import { expect, test, type Page } from "@playwright/test";

import { origins } from "../lib/servers.ts";

// The docs' sidebar keeps your place: going from page to page in a section leaves it as it was, scrolled where you
// left it, the same element, never drawn afresh; a page opened or reloaded shows its own link without moving the page;
// another section starts at the top of its list. Losing your place in a long list is a barrier to anyone who moves
// slowly through it: by keyboard, magnified, or by switch.
test.use({ viewport: { width: 1280, height: 800 }, reducedMotion: "reduce" });

const sidebar = (page: Page) => page.locator('aside [data-slot="scroll-area-viewport"]').first();
const components = `${origins.docs}/design-system/components`;
const near = (href: string) => `aside nav a[href="${href}"]`;

test("the sidebar holds its place from page to page in a section", async ({ page }) => {
  await page.goto(components);
  const view = sidebar(page);
  const target = page.locator(near("/design-system/components/theme-toggle"));
  // Down the list with the wheel, as someone would, until a link near the components' end shows.
  await view.hover();
  const shows = async () => {
    const [link, box] = [await target.boundingBox(), await view.boundingBox()];
    return Boolean(link && box && link.y > box.y && link.y + link.height < box.y + box.height);
  };
  for (let i = 0; i < 100 && !(await shows()); i++) {
    await page.mouse.wheel(0, 100);
    await page.waitForTimeout(50);
  }
  expect(await shows(), "the wheel scrolled the sidebar to the link").toBe(true);
  expect(await page.evaluate(() => scrollY), "the page stayed put").toBe(0);
  const before = await view.evaluate((el) => el.scrollTop);
  expect(before).toBeGreaterThan(500);
  await view.evaluate((el) => (el.dataset.kept = "yes"));

  // Clicked where it is: Playwright's own click would scroll it to the middle first.
  const box = (await target.boundingBox())!;
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await expect(page).toHaveURL(/\/theme-toggle$/);
  await expect(target).toHaveAttribute("aria-current", "page");
  expect(await view.evaluate((el) => el.dataset.kept), "the same sidebar, not a new one").toBe("yes");
  expect(await view.evaluate((el) => el.scrollTop)).toBe(before);

  await page.goBack();
  await expect(page).toHaveURL(/\/components$/);
  expect(await view.evaluate((el) => [el.dataset.kept, el.scrollTop])).toEqual(["yes", before]);
});

// The API's list streams in its reference's pages after the page shows: once it has, going from group to group keeps
// it, never swapping it back for the list without them.
test("the API's sidebar holds its place from group to group in the reference", async ({ page }) => {
  await page.goto(`${origins.docs}/api/reference`);
  const view = sidebar(page);
  const members = page.locator(near("/api/reference/members"));
  await expect(members).toBeVisible();
  await view.evaluate((el) => (el.dataset.kept = "yes"));
  for (const group of ["members", "invitations", "workspaces"]) {
    await page.locator(near(`/api/reference/${group}`)).click();
    await expect(page).toHaveURL(new RegExp(`/api/reference/${group}$`));
    await expect(page.locator(near(`/api/reference/${group}`))).toHaveAttribute("aria-current", "page");
    expect(await view.evaluate((el) => el.dataset.kept), `the same sidebar on ${group}`).toBe("yes");
  }
});

test("a page loaded afresh shows its own link, moving only the sidebar", async ({ page }) => {
  await page.goto(`${components}/theme-toggle`);
  const view = sidebar(page);
  const current = view.locator('[aria-current="page"]');
  await expect.poll(async () => view.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  const [link, box] = [(await current.boundingBox())!, (await view.boundingBox())!];
  expect(link.y).toBeGreaterThanOrEqual(box.y);
  expect(link.y + link.height).toBeLessThanOrEqual(box.y + box.height);
  expect(await page.evaluate(() => scrollY)).toBe(0);
});

test("another section starts at the top of its list", async ({ page }) => {
  await page.goto(`${components}/theme-toggle`);
  await expect.poll(async () => sidebar(page).evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  await page.getByRole("link", { name: "Engineering", exact: true }).first().click();
  await expect(page).toHaveURL(/\/engineering$/);
  expect(await sidebar(page).evaluate((el) => el.scrollTop)).toBe(0);
});

// The header holds still: its top row (the name and search) is whole at the top of a long page and at its very end,
// where the footer shows, and the page doesn't bounce past its ends, which would slide the sticky header up and out of
// view. Losing the search and the way home at the end of a page leaves a reader nowhere to go from there. The sidebar
// stays just under the header there too, never pushed up under it by the footer.
test("the header stays whole at the end of a long page", async ({ page }) => {
  await page.setViewportSize({ width: 1080, height: 720 });
  await page.goto(`${origins.docs}/engineering/architecture`);
  const row = page.getByRole("banner").locator(":scope > div").first();
  const top = await row.boundingBox();
  expect(top?.y).toBe(0);
  const rail = page.locator("aside").first();
  const stuck = await rail.evaluate((el) => parseFloat(getComputedStyle(el).top));
  // To the end with the wheel, as someone would, then End.
  await page.getByRole("main").hover();
  const atEnd = () => page.evaluate(() => scrollY + innerHeight >= document.documentElement.scrollHeight - 1);
  for (let i = 0; i < 100 && !(await atEnd()); i++) await page.mouse.wheel(0, 2000);
  await page.keyboard.press("End");
  await expect(page.getByRole("contentinfo")).toBeInViewport();
  expect(await page.evaluate(() => scrollY), "the page scrolled").toBeGreaterThan(1000);
  expect(await row.boundingBox(), "where it was at the top").toEqual(top);
  expect((await rail.boundingBox())?.y, "the sidebar just under the header").toBeCloseTo(stuck, 0);
  expect(await page.evaluate(() => getComputedStyle(document.documentElement).overscrollBehaviorY)).toBe("none");
});
