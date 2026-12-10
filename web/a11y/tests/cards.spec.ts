import { expect, test, type APIRequestContext } from "@playwright/test";

import { isTeamUrl } from "../../docs/lib/sections.ts";
import { metaContents, pngSize } from "../lib/cards.ts";
import { pages, workspace, type App } from "../lib/pages.ts";
import { docsProductionOrigin, memberState, origins } from "../lib/servers.ts";

// Every page's link card: its metadata names one image, at its own site's address (metadataBase, from the site's
// setting: SITE_PUBLIC_URL, APP_PUBLIC_URL or DOCS_PUBLIC_URL, this run's origins), as a large Twitter card, and that
// image is a 1200 by 630 PNG. In production, a team page's card is 404, as the page is; and a signed-in workspace
// page only ever shows the site's own card, drawn before any workspace was.

// Each card is fetched once, however many pages share it.
const checked = new Map<string, Promise<void>>();

async function card(request: APIRequestContext, app: App, html: string, where: string) {
  const images = metaContents(html, "og:image");
  expect(images, `${where}: one og:image`).toHaveLength(1);
  expect(metaContents(html, "twitter:card"), `${where}: a large card`).toEqual(["summary_large_image"]);
  const url = new URL(images[0]);
  expect(url.origin, `${where}: the card's address is the site's own`).toBe(origins[app]);
  const path = url.pathname + url.search;
  if (!checked.has(path)) {
    checked.set(
      path,
      (async () => {
        const res = await request.get(origins[app] + path);
        expect(res.status(), `${where}: ${path}`).toBe(200);
        expect(res.headers()["content-type"], `${where}: ${path}`).toBe("image/png");
        expect(pngSize(await res.body()), `${where}: ${path}`).toEqual({ width: 1200, height: 630 });
      })(),
    );
  }
  await checked.get(path);
  return url.pathname;
}

// Every page a visitor sees, signed out, from the scan's list: the site's, its sign-in pages, and every docs page. Not
// the operators' console's: it's for its operators alone, never shared, so it has no card.
const visits = pages().filter(
  (p) => p.app !== "sudo" && p.as === "visitor" && !p.state && !p.from && !p.path.includes("["),
);

for (const page of visits) {
  test(`${page.app} ${page.path} has its card`, async ({ request }) => {
    const res = await request.get(origins[page.app] + page.path);
    expect(res.status()).toBe(200);
    await card(request, page.app, await res.text(), `${page.app} ${page.path}`);
  });
}

test("a public page with its own card names it, not the site's", async ({ request }) => {
  for (const [app, path] of [
    ["www", "/pricing"],
    ["docs", "/get-started"],
    ["docs", "/api/reference"],
  ] as const) {
    const res = await request.get(origins[app] + path);
    const image = await card(request, app, await res.text(), `${app} ${path}`);
    expect(image, `${app} ${path}`).not.toBe("/opengraph-image");
  }
});

test("an API reference group has a card of its own", async ({ request }) => {
  const overview = await (await request.get(`${origins.docs}/api/reference`)).text();
  const group = overview.match(/href="(\/api\/reference\/[a-z0-9-]+)"/)?.[1];
  expect(group, "the overview links a group").toBeTruthy();
  const res = await request.get(origins.docs + group);
  const image = await card(request, "docs", await res.text(), `docs ${group}`);
  expect(image).toMatch(/^\/api\/reference\/[a-z0-9-]+\/opengraph-image/);
  const missing = await request.get(
    `${origins.docs}${image.replace(/\/api\/reference\/[^/]+/, "/api/reference/no-such-group")}`,
  );
  expect(missing.status()).toBe(404);
});

test("in production, a team page's card is 404 as the page is, and a public page's is served", async ({ request }) => {
  const team = pages().filter((p) => p.app === "docs" && isTeamUrl(p.path));
  expect(team.length).toBeGreaterThan(10);
  for (const { path } of team) {
    expect((await request.get(`${docsProductionOrigin}/og${path}`)).status(), `/og${path}`).toBe(404);
    expect((await request.get(docsProductionOrigin + path)).status(), path).toBe(404);
  }
  const res = await request.get(`${docsProductionOrigin}/og/get-started`);
  expect(res.status()).toBe(200);
  expect(pngSize(await res.body())).toEqual({ width: 1200, height: 630 });
});

test("a workspace's pages show only the site's own card, never one of the workspace", async ({ browser }) => {
  const context = await browser.newContext({ storageState: memberState });
  for (const path of [
    `/${workspace}`,
    `/${workspace}/settings/profile`,
    `/${workspace}/members`,
    "/settings/profile",
  ]) {
    const res = await context.request.get(origins.app + path);
    expect(res.status(), path).toBe(200);
    const html = await res.text();
    expect(await card(context.request, "app", html, `app ${path}`), path).toBe("/opengraph-image");
    for (const tag of ["og:image:alt", "og:title", "og:description"]) {
      for (const content of metaContents(html, tag)) {
        expect(content.toLowerCase(), `${path}: ${tag}`).not.toContain("northwind");
      }
    }
  }
  await context.close();
});
