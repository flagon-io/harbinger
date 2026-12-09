import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

import { comingSoonRedirect } from "@harbinger/config";

import { contactEmail, legalEmail, mainLinks, privacyEmail, publicPaths, securityEmail } from "./marketing.ts";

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

// The community chat is somewhere people go and come back from, so every link to it opens a new tab and says so: a
// NewTabLink, or a footer link marked newTab, which the footer renders as one. Nothing links to it any other way.
test("every link to the community chat opens a new tab", () => {
  const www = fileURLToPath(new URL("..", import.meta.url));
  const sources = readdirSync(www, { withFileTypes: true, recursive: true }).filter(
    (entry) =>
      entry.isFile() &&
      /\.tsx?$/.test(entry.name) &&
      !/\.test\.tsx?$/.test(entry.name) &&
      !/(^|[\\/])(node_modules|\.next)([\\/]|$)/.test(relative(www, entry.parentPath)),
  );
  let links = 0;
  for (const entry of sources) {
    const file = join(entry.parentPath, entry.name);
    const name = relative(www, file);
    for (const line of readFileSync(file, "utf8").split("\n")) {
      if (/discord\.gg/.test(line)) assert.equal(name, join("lib", "marketing.ts"), `${name} spells out the address`);
      if (!/\bdiscordUrl\b/.test(line) || /^\s*(import|export const)\b/.test(line)) continue;
      links++;
      assert.match(line, /<NewTabLink href=\{discordUrl\}|href: discordUrl, newTab: true\b/, `${name}: ${line.trim()}`);
    }
  }
  assert.ok(links >= 5, `the site links to the community chat (found ${links})`);
  const footer = readFileSync(join(app, "(site)", "footer.tsx"), "utf8");
  assert.match(
    footer,
    /if \(link\.newTab\) \{\s*return \(\s*<NewTabLink /,
    "the footer renders newTab as a NewTabLink",
  );
});
