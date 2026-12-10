import {
  expect,
  test,
  type Browser,
  type BrowserContext,
  type BrowserContextOptions,
  type Page,
} from "@playwright/test";

import { workspace } from "../lib/pages.ts";
import { measuredOrigins, memberState } from "../lib/servers.ts";

// What analytics may do in a browser, against the apps as production serves them with analytics on
// (playwright.config.ts's measuredEnv): PostHog starts and sends through the app's own /ingest, and stores nothing on
// the device, no cookie and nothing in local or session storage, on the site, the docs, the app's public pages and
// the signed-in app alike; and Global Privacy Control, sent as the request's Sec-GPC header or as
// navigator.globalPrivacyControl, means it never starts at all (docs/engineering/observability.md#privacy).

// PostHog drops what a headless or automated browser sends, as a bot's: each context here is the same Chrome, saying
// it's headed and driven by no one, so PostHog sends what it would for a person.
async function visitor(browser: Browser, options: BrowserContextOptions = {}) {
  const userAgent = `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/${browser.version()} Safari/537.36`;
  const context = await browser.newContext({ userAgent, ...options });
  await context.addInitScript(() => {
    Object.defineProperty(Navigator.prototype, "webdriver", { configurable: true, get: () => false });
    Object.defineProperty(Navigator.prototype, "userAgentData", { configurable: true, get: () => undefined });
  });
  return context;
}

// The sites' own, not analytics': the theme, in its cookie, which every page keeps, and in the app, which has the
// controls to choose it, its copy in local storage (ThemeProvider in @harbinger/ui). The privacy policy names both.
const ownCookies = new Set(["harbinger-theme"]);
const own = new Set(["cookie:harbinger-theme", "localStorage:theme"]);

// Every key a script writes to the browser's storage and every cookie it sets, recorded as the page makes it, before
// any of the page's own scripts run, and forgotten again when the script removes it: what's left was kept. posthog-js
// checks that storage works by writing a test value and removing it at once, which keeps nothing; anything it kept,
// an ID, a session or a consent, would be left here.
const recordWrites = () => {
  const kept = new Set<string>();
  (window as unknown as { __kept: Set<string> }).__kept = kept;
  const where = (storage: Storage) => (storage === window.sessionStorage ? "sessionStorage" : "localStorage");
  const { setItem, removeItem } = Storage.prototype;
  Storage.prototype.setItem = function (key: string, value: string) {
    kept.add(`${where(this)}:${key}`);
    return setItem.call(this, key, value);
  };
  Storage.prototype.removeItem = function (key: string) {
    kept.delete(`${where(this)}:${key}`);
    return removeItem.call(this, key);
  };
  const cookie = Object.getOwnPropertyDescriptor(Document.prototype, "cookie")!;
  Object.defineProperty(Document.prototype, "cookie", {
    configurable: true,
    get() {
      return cookie.get!.call(this);
    },
    set(value: string) {
      const name = `cookie:${value.split("=")[0].trim()}`;
      if (/;\s*(max-age=0|expires=thu, 01 jan 1970)/i.test(value)) kept.delete(name);
      else kept.add(name);
      cookie.set!.call(this, value);
    },
  });
};

/** Requests the page sends to its app's /ingest, PostHog's way in, as they're made. */
function ingestRequests(page: Page): string[] {
  const seen: string[] = [];
  page.on("request", (request) => {
    const url = new URL(request.url());
    if (url.pathname === "/ingest" || url.pathname.startsWith("/ingest/")) seen.push(url.pathname);
  });
  return seen;
}

/** What's on the device: the context's cookies, the origin's storage, and every write the page's scripts kept. */
async function stored(context: BrowserContext, page: Page) {
  return {
    cookies: (await context.cookies())
      .map((c) => c.name)
      .filter((name) => !ownCookies.has(name))
      .sort(),
    storage: (
      await page.evaluate(() => [
        ...Object.keys(localStorage).map((k) => `localStorage:${k}`),
        ...Object.keys(sessionStorage).map((k) => `sessionStorage:${k}`),
      ])
    ).filter((key) => !own.has(key)),
    kept: (await page.evaluate(() => [...(window as unknown as { __kept: Set<string> }).__kept])).filter(
      (key) => !own.has(key),
    ),
  };
}

// PostHog starts once the page is idle, or at most four seconds after it loads (@harbinger/ui/lib/analytics): a page
// that's sent nothing by then, and a little after, never will.
const startsBy = 8_000;

const visitorPages = [
  ["the site", `${measuredOrigins.www}/`],
  ["the site's pricing", `${measuredOrigins.www}/pricing`],
  ["the docs", `${measuredOrigins.docs}/get-started`],
  ["the app's sign-in", `${measuredOrigins.app}/login`],
  ["the app's sign-up", `${measuredOrigins.app}/signup`],
] as const;

for (const [name, url] of visitorPages) {
  test(`${name}: analytics run, and store nothing on the device`, async ({ browser }) => {
    const context = await visitor(browser);
    await context.addInitScript(recordWrites);
    const page = await context.newPage();
    const ingest = ingestRequests(page);
    const sent = page.waitForRequest((r) => new URL(r.url()).pathname.startsWith("/ingest/"), { timeout: 30_000 });
    await page.goto(url);
    await sent; // PostHog started, and sent its first events through our own origin
    await page.waitForTimeout(1_000);
    expect(ingest.length).toBeGreaterThan(0);
    expect(await stored(context, page)).toEqual({ cookies: [], storage: [], kept: [] });
    await context.close();
  });
}

// The signed-in app keeps its own cookies (the session, the last workspace, the sidebar), so it's measured against
// itself: the same page, the same person, with analytics on and with them off (Global Privacy Control). Analytics add
// nothing.
test("the signed-in app: analytics run, and add nothing to the device", async ({ browser }) => {
  const visit = async (gpc: boolean) => {
    const context = await visitor(browser, {
      storageState: memberState,
      extraHTTPHeaders: gpc ? { "Sec-GPC": "1" } : {},
    });
    await context.addInitScript(recordWrites);
    const page = await context.newPage();
    const ingest = ingestRequests(page);
    await page.goto(`${measuredOrigins.app}/${workspace}`);
    await expect(page).toHaveURL(`${measuredOrigins.app}/${workspace}`);
    if (gpc) await page.waitForTimeout(startsBy);
    else await page.waitForRequest((r) => new URL(r.url()).pathname.startsWith("/ingest/"), { timeout: 30_000 });
    await page.waitForTimeout(1_000);
    const found = { ...(await stored(context, page)), sent: ingest.length > 0 };
    await context.close();
    return found;
  };
  const off = await visit(true);
  const on = await visit(false);
  expect(off.sent).toBe(false);
  expect(on.sent).toBe(true);
  expect(on.cookies).toEqual(off.cookies);
  expect(on.storage).toEqual(off.storage);
  expect(on.kept.sort()).toEqual(off.kept.sort());
});

for (const [name, url] of visitorPages) {
  test(`${name}: the Sec-GPC header means no analytics at all`, async ({ browser }) => {
    const context = await visitor(browser, { extraHTTPHeaders: { "Sec-GPC": "1" } });
    const page = await context.newPage();
    const ingest = ingestRequests(page);
    await page.goto(url);
    // The server never hands the page PostHog's settings.
    expect(await page.content()).not.toContain("phc_a11y_never_reaches_posthog");
    await page.waitForTimeout(startsBy);
    expect(ingest).toEqual([]);
    await context.close();
  });
}

test("navigator.globalPrivacyControl means no analytics, even on a page served with them on", async ({ browser }) => {
  test.setTimeout(visitorPages.length * (startsBy + 10_000));
  const context = await visitor(browser);
  await context.addInitScript(() => {
    Object.defineProperty(Navigator.prototype, "globalPrivacyControl", { configurable: true, get: () => true });
  });
  for (const [, url] of visitorPages) {
    const page = await context.newPage();
    const ingest = ingestRequests(page);
    await page.goto(url);
    expect(await page.content(), url).toContain("phc_a11y_never_reaches_posthog");
    await page.waitForTimeout(startsBy);
    expect(ingest, url).toEqual([]);
    await page.close();
  }
  await context.close();
});

test("an event carrying Sec-GPC is dropped at /ingest, never passed on", async ({ request }) => {
  for (const origin of Object.values(measuredOrigins)) {
    const res = await request.post(`${origin}/ingest/e/`, { headers: { "Sec-GPC": "1" }, data: "[]" });
    expect(res.status(), origin).toBe(204);
  }
});
