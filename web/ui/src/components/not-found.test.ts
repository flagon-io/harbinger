// NotFound, rendered on the server: one h1, in its own main or none inside a frame, with the address asked for and
// somewhere to go.
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

// Next.js's entry points ("next/navigation") are files without an extension, which Node needs spelled out.
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    nextResolve(/^next\/[\w-]+$/.test(specifier) ? `${specifier}.js` : specifier, context),
});

const { NotFound } = await import("./not-found.tsx");
const { pathLimit, shownPath } = await import("./requested-path.tsx");

const count = (html: string, re: RegExp) => html.match(re)?.length ?? 0;

test("a 404 is one h1 in its own main, the skip link's target, with the way home", () => {
  const html = renderToStaticMarkup(createElement(NotFound));
  assert.equal(count(html, /<h1\b/g), 1);
  assert.match(html, /<main id="content"/);
  assert.match(html, /<h1[^>]*>This page isn(&#x27;|')t here<\/h1>/);
  assert.match(html, /<a href="\/"[^>]*>Go home<\/a>/);
  assert.doesNotMatch(html, /<nav/);
});

test("inside a frame with a main of its own, a 404 is no landmark, and lists where to go next", () => {
  const html = renderToStaticMarkup(
    createElement(NotFound, {
      landmark: false,
      links: [
        { href: "/w", label: "Workspace home", description: "Where it starts." },
        { href: "/settings/workspaces", label: "Your workspaces" },
      ],
      linksLabel: "Places to go",
    }),
  );
  assert.doesNotMatch(html, /<main|id="content"/);
  assert.equal(count(html, /<h1\b/g), 1);
  assert.match(html, /<nav aria-label="Places to go"/);
  assert.match(html, /<a href="\/w"[^>]*><span[^>]*>Workspace home<\/span><span[^>]*>Where it starts\.<\/span><\/a>/);
  assert.match(html, /<a href="\/settings\/workspaces"/);
});

test("a requested path is shown as it came, cut short past the limit", () => {
  assert.equal(shownPath("/no/such/page"), "/no/such/page");
  const long = "/" + "a".repeat(200);
  assert.equal(shownPath(long).length, pathLimit);
  assert.ok(shownPath(long).endsWith("…"));
});
