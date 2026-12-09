import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { test } from "node:test";

import { defaultImage, publicPage, siteDescription } from "@harbinger/ui/lib/metadata";
import { card, cardAlt, cardSite, pages } from "./pages.ts";

const app = join(import.meta.dirname, "..", "app");

// Every file under app/, as a path relative to it with forward slashes.
function files(dir = app): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? files(join(dir, e.name)) : [relative(app, join(dir, e.name)).replaceAll("\\", "/")],
  );
}

// The page.tsx serving a public page's path: under (site), its route groups left out of the address.
function pageFile(path: string): string {
  const found = files().filter(
    (f) =>
      f.startsWith("(site)/") &&
      f.endsWith("/page.tsx") &&
      `/${dirOf(f)}`.replace(/\/$/, "") === (path === "/" ? "" : path),
  );
  assert.equal(found.length, 1, `one page.tsx serves ${path}`);
  return found[0];
}
const dirOf = (file: string) =>
  dirname(file)
    .split("/")
    .filter((s) => !/^\(.+\)$/.test(s) && s !== ".")
    .join("/");

test("every public page reads its metadata from pages.ts, and has its card beside it or names the site's", () => {
  for (const [key, page] of Object.entries(pages)) {
    const file = pageFile(page.path);
    assert.ok(readFileSync(join(app, file), "utf8").includes(`publicPage(pages.${key})`), `${file} reads pages.${key}`);
    const own = existsSync(join(app, dirname(file), "opengraph-image.tsx"));
    assert.equal(
      own,
      "ownImage" in page && page.ownImage === true,
      `${page.path}: ownImage says whether it has a card`,
    );
    const meta = publicPage(page);
    assert.deepEqual("images" in meta.openGraph ? meta.openGraph.images : undefined, own ? undefined : [defaultImage]);
  }
});

test("every page of the site's is in pages.ts", () => {
  const served = files()
    .filter((f) => f.startsWith("(site)/") && f.endsWith("/page.tsx"))
    .map((f) => `/${dirOf(f)}`.replace(/^\/$/, "/"));
  assert.deepEqual(
    served.sort(),
    Object.values(pages)
      .map((p) => p.path)
      .sort(),
  );
});

test("the site's card is at the root, and no card is drawn for the signed-in app or the sign-in pages", () => {
  assert.ok(existsSync(join(app, "opengraph-image.tsx")));
  assert.equal(defaultImage.url, "/opengraph-image");
  for (const f of files()) {
    if (!/(^|\/)(opengraph|twitter)-image\.[jt]sx?$/.test(f) || f === "opengraph-image.tsx") continue;
    assert.ok(
      f.startsWith("(site)/"),
      `${f} draws a card outside the public site, where a workspace's data could reach it`,
    );
    // Each is static: it draws from pages.ts alone, never from the request, a cookie or the API.
    const source = readFileSync(join(app, f), "utf8");
    assert.doesNotMatch(source, /next\/headers|cookies\(|params|@\/lib\/api/, `${f} reads the request`);
  }
});

test("a card says what its page says", () => {
  assert.deepEqual(card(pages.pricing), {
    title: "Pricing",
    description: pages.pricing.description,
    eyebrow: undefined,
    site: cardSite,
  });
  assert.equal(card(pages.home).title, "The platform a business runs on");
  assert.equal(card(pages.terms).eyebrow, "Legal");
  assert.equal(cardAlt(pages.pricing), "Harbinger: Pricing");
  assert.equal(cardAlt(pages.home), `Harbinger: ${siteDescription}`);
});
