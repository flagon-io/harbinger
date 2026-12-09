import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

import { comingSoonRedirect } from "@harbinger/config";

import { contactEmail, legalEmail, mainLinks, privacyEmail, publicPaths, securityEmail } from "./marketing.ts";

const app = fileURLToPath(new URL("../app", import.meta.url));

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

// Signing up and in, and every signed-in page, are the app's (web/app), so www's pages are all the site's: each is in
// the sitemap, and stays on www (lib/moved.ts).
test("the sitemap lists every page of the site, and nothing that isn't a page", () => {
  const pages = pagesUnder(app);
  assert.deepEqual([...pages].sort(), [...publicPaths].sort());
  assert.equal(new Set(publicPaths).size, publicPaths.length, "no page is listed twice");
});

test("coming soon closes every public page but home", () => {
  for (const path of publicPaths) {
    assert.equal(comingSoonRedirect(path), path === "/" ? null : "/", path);
  }
});

test("each kind of question has its own address, on the domain that receives it", () => {
  const addresses = [contactEmail, privacyEmail, legalEmail, securityEmail];
  for (const address of addresses) assert.match(address, /^[a-z]+@useharbinger\.com$/, address);
  assert.equal(new Set(addresses).size, addresses.length, "no two kinds share one");
  assert.ok(!addresses.some((address) => address.startsWith("hello@")), "hello@ was never a mailbox");
});

// The API sends mail as the contact address, so a reply to an email reaches someone: hello@ has no mailbox.
test("production's mail comes from the contact address, and staging's from its own", () => {
  const mailFrom = (environment: string) => {
    const path = fileURLToPath(new URL(`../../../.deploy/fly/${environment}/api.fly.toml`, import.meta.url));
    return /^\s*MAIL_FROM = "Harbinger <([^>]+)>"$/m.exec(readFileSync(path, "utf8"))?.[1];
  };
  assert.equal(mailFrom("production"), contactEmail);
  assert.equal(mailFrom("staging"), contactEmail.replace(/\.com$/, ".dev"));
});

// The repository's own pages can't import an address, so they're checked against the one the site uses.
test("SECURITY.md, TRADEMARKS.md and ACCESSIBILITY.md give the addresses the site does", () => {
  const read = (name: string) => readFileSync(fileURLToPath(new URL(`../../../${name}`, import.meta.url)), "utf8");
  const security = read("SECURITY.md");
  const trademarks = read("TRADEMARKS.md");
  const accessibility = read("ACCESSIBILITY.md");
  assert.ok(security.includes(securityEmail), "SECURITY.md falls back to the security address");
  assert.ok(
    security.indexOf("security/advisories/new") < security.indexOf(securityEmail),
    "GitHub first, email the fallback",
  );
  assert.ok(trademarks.includes(`<${legalEmail}>`), "TRADEMARKS.md asks for permission at the legal address");
  assert.ok(
    accessibility.includes(`<${contactEmail}>`),
    "ACCESSIBILITY.md takes reports by email at the contact address",
  );
  for (const text of [security, trademarks, accessibility]) assert.doesNotMatch(text, /hello@/);
});

test("the header links only to public pages", () => {
  for (const link of mainLinks) {
    assert.ok((publicPaths as readonly string[]).includes(link.href), link.href);
    assert.ok(existsSync(join(app, "(site)", link.href.slice(1), "page.tsx")), `${link.href} has a page`);
  }
});
