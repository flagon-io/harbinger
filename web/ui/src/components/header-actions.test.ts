// HeaderActions, rendered on the server: the way into the product for someone signed out and for someone the app's
// hint says is signed in, the theme after a hairline, and what folds away below lg when there's a menu to hold it.
// How it looks in a browser, at each width, is the a11y suite's to see.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { HeaderActions, HeaderLogo, HeaderRow, appLinks, headerAction, headerLink, headerMenuButton } =
  await import("./header-actions.tsx");
const { buttonVariants } = await import("./ui/button.tsx");

const app = "https://app.example.test";
const menu = createElement("button", { id: "menu" }, "Menu");
const render = (props: Parameters<typeof HeaderActions>[0]) =>
  renderToStaticMarkup(createElement(HeaderActions, props));

// The anchor whose text is label, with its attributes.
function link(html: string, label: string) {
  return new RegExp(`<a ([^>]*)>${label}</a>`).exec(html)?.[1];
}

const escaped = (classes: string) => classes.replace(/&/g, "&amp;").replace(/'/g, "&#x27;");

test("the app's pages are where the app serves them", () => {
  assert.deepEqual(appLinks(app), { signIn: `${app}/login`, signUp: `${app}/signup`, open: `${app}/` });
});

test("the way in is shadcn's default button, a finger's 44 pixels on a phone", () => {
  assert.equal(headerAction, buttonVariants({ className: "max-md:h-11" }));
});

test("signed out, Sign in is a quiet link and Sign up the header's one solid button", () => {
  const html = render({ app, menu });
  const signIn = link(html, "Sign in");
  const signUp = link(html, "Sign up");
  assert.ok(signIn && signUp, html);
  assert.match(signIn, new RegExp(`href="${app}/login"`));
  assert.match(signUp, new RegExp(`href="${app}/signup"`));
  assert.ok(signUp.includes(`class="${escaped(headerAction)}"`), signUp);
  assert.doesNotMatch(html, />Open app</);
  assert.ok(html.indexOf("Sign in") < html.indexOf("Sign up"), "Sign in comes first");
});

test("hinted signed in, Open app is the solid button, and there's no Sign in or Sign up", () => {
  const html = render({ app, signedIn: true, menu });
  const open = link(html, "Open app");
  assert.ok(open, html);
  assert.match(open, new RegExp(`href="${app}/"`));
  assert.ok(open.includes(`class="${escaped(headerAction)}"`), open);
  assert.doesNotMatch(html, />Sign (in|up)</);
});

test("the site's links come first, then the way in, the hairline, the theme and the menu", () => {
  const html = render({ app, menu, links: createElement("a", { href: "/api/reference" }, "API reference") });
  const order = ["API reference", "Sign in", "Sign up", 'aria-hidden="true"', "Theme:", 'id="menu"'].map((s) =>
    html.indexOf(s),
  );
  assert.ok(
    order.every((at) => at >= 0),
    html,
  );
  assert.deepEqual(
    [...order].sort((a, b) => a - b),
    order,
    html,
  );
});

test("with a menu, below lg only the way in and the menu stay", () => {
  const html = render({ app, menu, links: createElement("a", { href: "/x" }, "X") });
  assert.match(html, /<div class="[^"]*\bmax-lg:hidden\b[^"]*"><a href="\/x">X<\/a><\/div>/, "the links fold");
  assert.match(link(html, "Sign in") ?? "", /\bmax-lg:hidden\b/, "Sign in folds");
  assert.doesNotMatch(link(html, "Sign up") ?? "", /\bmax-lg:hidden\b/, "the way in stays");
  assert.match(html, /<span aria-hidden="true" class="[^"]*\bmax-lg:hidden\b/, "the hairline folds");
  assert.match(html, /<button[^>]*aria-label="Theme: [^"]*"[^>]*class="[^"]*\bmax-lg:hidden\b/, "the theme folds");
});

test("without a menu, nothing folds: there'd be nowhere else to find it", () => {
  const html = render({ app, links: createElement("a", { href: "/x" }, "X") });
  assert.doesNotMatch(html, /max-lg:hidden/);
});

test("without the app, only the theme: no way in and no hairline", () => {
  const html = render({});
  assert.doesNotMatch(html, /<a\b|aria-hidden="true" class/);
  assert.match(html, /aria-label="Theme: /);
});

test("a header's links are ghost buttons, its menu's button a finger's 44 pixels, and its row the page's", () => {
  assert.match(headerLink(), /\bhover:bg-muted\b|\bhover:bg-accent\b/);
  assert.match(headerLink("max-lg:hidden"), /\bmax-lg:hidden\b/);
  assert.equal(headerMenuButton, "size-11 lg:hidden");
  const row = renderToStaticMarkup(createElement(HeaderRow, null, "x"));
  for (const c of ["h-header-row", "max-w-page", "mx-auto", "px-4", "md:px-6"]) {
    assert.match(row, new RegExp(`class="[^"]*(?<![\\w:-])${c}(?![\\w-])`), c);
  }
});

// The logo: the full lockup from sm up, the mark alone below it, each named, and never both shown.
test("the logo is the full lockup from sm up and the mark alone below it, each named once", () => {
  const html = renderToStaticMarkup(createElement(HeaderLogo));
  const [lockup, mark] = html.split(/(?=<svg\b[^>]*role="img")/);
  assert.ok(mark, html);
  assert.match(lockup, /^<span\b[^>]*class="[^"]*\bmax-sm:hidden\b/, html);
  assert.doesNotMatch(lockup, /(?<![:\w-])sm:hidden\b/);
  assert.match(lockup, />Harbinger<\/span>$/, "the lockup's name is its text");
  // The lockup's own mark is hidden, so from sm up the link is named by the word alone.
  assert.match(lockup, /<svg\b[^>]*aria-hidden="true"/);
  assert.match(mark, /^<svg\b[^>]*class="[^"]*(?<![:\w-])sm:hidden\b/);
  assert.doesNotMatch(mark, /max-sm:hidden/);
  assert.match(mark, /\baria-label="Harbinger home"/);
  assert.match(mark, /<title>Harbinger home<\/title>/);
});
