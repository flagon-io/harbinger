import assert from "node:assert/strict";
import { existsSync, readdirSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

import { comingSoonRedirect } from "@harbinger/config";

import { mainLinks, publicPaths } from "./marketing.ts";

const app = fileURLToPath(new URL("../app", import.meta.url));

// The pages in the site's groups that are nobody's search result: those that need you signed in, and the
// authorization page, which only an app's request opens (and which tells crawlers not to index it).
const signedIn = new Set(["/new", "/oauth/authorize"]);

// The address of every page.tsx under dir, route groups ("(site)") left out of it, as Next.js does.
function pagesUnder(dir: string): string[] {
  const found: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true, recursive: true })) {
    if (entry.isFile() && entry.name === "page.tsx") {
      const segments = relative(app, entry.parentPath)
        .split(sep)
        .filter((segment) => segment && !/^\(.+\)$/.test(segment));
      found.push(`/${segments.join("/")}`);
    }
  }
  return found;
}

test("the sitemap lists every page of the site and of signing up and in, and nothing that isn't a page", () => {
  // A page per thing ("/invitations/[invitationId]") is no one address to list, and each is someone's alone.
  const pages = [...pagesUnder(join(app, "(site)")), ...pagesUnder(join(app, "(auth)"))].filter(
    (path) => !signedIn.has(path) && !path.includes("["),
  );
  assert.deepEqual([...pages].sort(), [...publicPaths].sort());
  assert.equal(new Set(publicPaths).size, publicPaths.length, "no page is listed twice");
});

test("coming soon closes every public page but home", () => {
  for (const path of publicPaths) {
    assert.equal(comingSoonRedirect(path), path === "/" ? null : "/", path);
  }
});

test("the header links only to public pages", () => {
  for (const link of mainLinks) {
    assert.ok((publicPaths as readonly string[]).includes(link.href), link.href);
    assert.ok(existsSync(join(app, "(site)", link.href.slice(1), "page.tsx")), `${link.href} has a page`);
  }
});
