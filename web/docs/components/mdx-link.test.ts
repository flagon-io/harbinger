// A page's links, rendered: the community chat's opens a new tab and says so, wherever a page links to it; the rest
// open where they are.
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { registerHooks } from "node:module";
import { join } from "node:path";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

import { markdownLinks } from "../lib/links.ts";
import { newTabHosts, opensInNewTab } from "../lib/new-tab.ts";

// Next.js resolves its own entry points ("next/link") and imports without an extension; Node needs each spelled out.
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (/^next\/[\w-]+$/.test(specifier)) return nextResolve(`${specifier}.js`, context);
    if (/^\.\.\/lib\/[\w-]+$/.test(specifier)) return nextResolve(`${specifier}.ts`, context);
    return nextResolve(specifier, context);
  },
});

// Rendered as Harbinger Cloud's production names its addresses, so a link to one is left as it's written.
Object.assign(process.env, {
  APP_ENV: "test",
  SITE_PUBLIC_URL: "https://useharbinger.com",
  APP_PUBLIC_URL: "https://app.useharbinger.com",
  API_PUBLIC_URL: "https://api.useharbinger.com",
  MCP_PUBLIC_URL: "https://mcp.useharbinger.com",
  DOCS_PUBLIC_URL: "https://docs.useharbinger.com",
});
const { MdxLink } = await import("./mdx-link.tsx");

const app = join(import.meta.dirname, "..");
const repo = join(app, "..", "..");

function render(href: string): string {
  return renderToStaticMarkup(createElement(MdxLink, { href }, "label"));
}

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : [path];
  });
}

test("a link to the community chat opens a new tab, with no handle on the docs, and says so", () => {
  const chat = "https://discord.gg/abc";
  const html = render(chat);
  // The address is matched with "." for its quotes, so the docs' link check doesn't take this pattern for a link.
  assert.equal(/^<a href=.([^"]+). /.exec(html)?.[1], chat);
  assert.ok(html.includes(` target="_blank" rel="noopener noreferrer">label<svg `), html);
  assert.match(html, /<span class="sr-only"> \(opens in a new tab\)<\/span><\/a>$/);
});

test("every other link opens where it is", () => {
  for (const href of ["/get-started", "https://github.com/flagon-io/harbinger", "#errors", "mailto:hey@example.com"]) {
    assert.doesNotMatch(render(href), /target=|opens in a new tab/, href);
  }
  assert.equal(opensInNewTab("http://discord.gg/abc"), false, "only over https");
  assert.equal(opensInNewTab("https://discord.gg.example.com/abc"), false, "only the host itself");
});

test("the docs' links to the community chat are all caught, and so is the site's address for it", () => {
  const links = files(join(app, "content", "docs"))
    .filter((file) => /\.mdx?$/.test(file))
    .flatMap((file) => markdownLinks(readFileSync(file, "utf8")))
    .filter((href) => /discord\.gg/.test(href));
  assert.ok(links.length > 0, "the support page links to the community chat");
  for (const href of links) assert.ok(opensInNewTab(href), href);

  const site = readFileSync(join(repo, "web", "www", "lib", "marketing.ts"), "utf8");
  const url = /export const discordUrl = "([^"]+)"/.exec(site)?.[1];
  assert.ok(url && newTabHosts.includes(new URL(url).host), "the site's address for the chat is a new-tab host");
});
