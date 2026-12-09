import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

import { comingSoonRedirect } from "@harbinger/config";

import { hasSocialIcon } from "@harbinger/ui/lib/social-icons";

import {
  contactEmail,
  discordUrl,
  legalEmail,
  linkedinUrl,
  mainLinks,
  privacyEmail,
  publicPaths,
  securityEmail,
  socialLinks,
} from "./marketing.ts";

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

// The community chat is somewhere people go and come back from, so every link to it opens a new tab and says so: a
// NewTabLink, or its social link, which the footer renders as one. Nothing links to it any other way.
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
      assert.match(
        line,
        /<NewTabLink href=\{discordUrl\}|^\s*\{ network: "discord", label: "Discord", href: discordUrl, enabled: true \},$/,
        `${name}: ${line.trim()}`,
      );
    }
  }
  assert.ok(links >= 5, `the site links to the community chat (found ${links})`);
  const footer = readFileSync(join(app, "(site)", "footer.tsx"), "utf8");
  assert.match(
    footer,
    /socialLinks\.flatMap\([\s\S]*?<NewTabLink\s+href=\{href\}\s+arrow=\{false\}[\s\S]*?<SocialIcon logo=\{logo\}[^>]*\/>\s*<span className="sr-only">\{name\}<\/span>\s*<\/NewTabLink>/,
    "the footer renders each social link that's on as a NewTabLink named for its account, a logo without the arrow",
  );
  assert.match(
    footer,
    /owner = "Harbinger"[\s\S]*?name: `\$\{owner\} on \$\{label\}`/,
    "a link is named Harbinger on its network, or its owner's when the account isn't Harbinger's",
  );
  assert.doesNotMatch(footer, /<a [^>]*target=/, "the footer opens a new tab only through NewTabLink");
});

// A network that's off still shows, dimmed, where Harbinger will be: a span, not a link, so it can't be focused or
// clicked, named for a screen reader as coming soon. Only one that's on, with an address, is a link.
test("the footer shows a social link that's off as a named image that isn't a link", () => {
  const footer = readFileSync(join(app, "(site)", "footer.tsx"), "utf8");
  assert.match(footer, /href: enabled \? href : undefined/, "only a link that's on gets its address");
  assert.match(
    footer,
    /\{href \? \(\s*<NewTabLink[\s\S]*?<\/NewTabLink>\s*\) : \(\s*<span\s+role="img"\s+aria-label=\{`\$\{name\}, coming soon`\}\s+className=\{`\$\{socialClass\} \$\{rest\} opacity-50`\}\s*>\s*<SocialIcon logo=\{logo\}[^>]*\/>\s*<\/span>\s*\)\}/,
  );
  const start = footer.indexOf('role="img"');
  assert.ok(start > 0);
  const off = footer.slice(start, footer.indexOf("</span>", start));
  assert.doesNotMatch(off, /tabIndex|onClick|href|hover:|focus/, "it can't be focused or clicked, and doesn't react");
});

// A logo whose company allows only its own colors is never muted, at rest or anywhere else.
test("the footer draws a logo that allows only its own colors in the text's full color", () => {
  const footer = readFileSync(join(app, "(site)", "footer.tsx"), "utf8");
  assert.match(footer, /logo\.ownColorsOnly \? "text-foreground" : "text-muted-foreground"/);
  assert.doesNotMatch(/const socialClass = "[^"]*"/.exec(footer)?.[0] ?? "", /text-/, "its rest color is rest's alone");
});

// The social links: only what's on shows, each on https, and the chat's is the community chat's one address.
test("every social link that's on has an https address and a logo, and the chat's is the community's", () => {
  const on = socialLinks.filter((link) => link.enabled);
  assert.ok(on.length > 0, "at least the community chat is on");
  for (const link of on) {
    assert.ok(link.href, `${link.label} is on without an address`);
    assert.equal(new URL(link.href).protocol, "https:", link.label);
    assert.ok(hasSocialIcon(link.network), `${link.label} has no logo in SocialIcon`);
  }
  assert.equal(socialLinks.find((link) => link.network === "discord")?.href, discordUrl);
  assert.equal(new Set(socialLinks.map((link) => link.network)).size, socialLinks.length, "no network twice");
  // The repository stays off until it's agreed it belongs beside the chat.
  assert.equal(socialLinks.find((link) => link.network === "github")?.enabled, false);
});

// Every network has its logo, so each shows, dimmed, until its account is there. LinkedIn is Flagon's company page.
test("every social network has a logo, and LinkedIn is Flagon's page", () => {
  for (const link of socialLinks) {
    if (link.href) assert.equal(new URL(link.href).protocol, "https:", link.label);
    assert.ok(hasSocialIcon(link.network), `${link.label} has no logo`);
  }
  const linkedin = socialLinks.find((link) => link.network === "linkedin");
  assert.deepEqual(linkedin, {
    network: "linkedin",
    label: "LinkedIn",
    owner: "Flagon",
    href: linkedinUrl,
    enabled: true,
  });
  assert.equal(linkedinUrl, "https://www.linkedin.com/company/flagon-io");
});
