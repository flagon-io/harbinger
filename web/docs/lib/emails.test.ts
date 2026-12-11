import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import { test } from "node:test";

import {
  byService,
  type Email,
  emailAssets,
  emailHref,
  emailKey,
  emailParam,
  emailRecords,
  galleryPath,
  htmlDocument,
  emailPathRedirect,
  plainTextDocument,
  plainTextHeight,
  selectedEmail,
  serviceTitle,
} from "./emails.ts";

const root = join(import.meta.dirname, "..");
const gallery = JSON.parse(readFileSync(join(root, "generated/emails/index.json"), "utf8")) as { emails: Email[] };

test("a plain-text email's document escapes its text and keeps its lines", () => {
  const doc = plainTextDocument('Code <b>1</b> & "more"\n\nNext', "light");
  assert.match(doc, /Code &lt;b&gt;1&lt;\/b&gt; &amp; &quot;more&quot;\n\nNext<\/body>/);
  assert.doesNotMatch(doc, /<b>/);
  assert.match(doc, /white-space:pre-wrap/);
  assert.match(doc, /content="light"/);
  assert.match(plainTextDocument("x", "dark"), /content="dark"/);
  assert.match(plainTextDocument("x", "dark", "n0nce"), /<style nonce="n0nce">/);
});

test("an HTML email's document follows the toggle's scheme, not the reader's", () => {
  const html = "<style>a{}@media (prefers-color-scheme: dark) { .x { color: red } }</style>";
  assert.equal(htmlDocument(html, "dark"), "<style>a{}@media all { .x { color: red } }</style>");
  assert.equal(htmlDocument(html, "light"), "<style>a{}@media not all { .x { color: red } }</style>");
});

test("an HTML email's document shows the wordmark from this site, and its style sheet carries the nonce", () => {
  const html = `<style>x</style><img src="${emailAssets}wordmark.png"><img src="https://elsewhere.test/a.png">`;
  const doc = htmlDocument(html, "light", { assets: { "wordmark.png": "/_next/static/media/w.png" }, nonce: "n0nce" });
  assert.equal(
    doc,
    `<style nonce="n0nce">x</style><img src="/_next/static/media/w.png"><img src="https://elsewhere.test/a.png">`,
  );
});

test("every email in the gallery has its HTML, on the brand's template, its wordmark from production's www", () => {
  for (const email of gallery.emails) {
    assert.match(email.html, /^<!DOCTYPE html>/, `${email.service}/${email.id} has no HTML`);
    assert.ok(email.html.includes(`${emailAssets}wordmark-void-on-bone@2x.png`), `${email.id}'s wordmark`);
    assert.ok(email.html.includes("@media (prefers-color-scheme: dark)"), `${email.id}'s dark scheme`);
    const html = readFileSync(join(root, "generated/emails", email.service, `${email.id}.html`), "utf8");
    assert.equal(html.replace(/\r\n/g, "\n"), email.html, `${email.id}.html isn't the index's: run make generate`);
  }
});

test("a plain-text email is taller on a phone, and as tall as its lines", () => {
  const text = `${"word ".repeat(60)}\n\nShort.\n`;
  assert.ok(plainTextHeight(text, 375) > plainTextHeight(text, 640));
  assert.equal(plainTextHeight("One.\n", 640), 2 * 24 + 2 * 24);
  assert.equal(plainTextHeight("One.\n\nTwo.\n", 640), 2 * 24 + 4 * 24);
});

// The Go side keeps every email previewed (cmd/harbinger's TestEveryEmailHasAPreview) and the index current
// (TestEmailGalleryIsCurrent); here, every email in the index can be reached on the gallery's one page, by its link.
test("every email in the gallery is on its page, at a link of its own", () => {
  assert.ok(gallery.emails.length > 0, "the gallery is empty");
  const keys = new Set<string>();
  for (const email of gallery.emails) {
    assert.ok(email.subject && email.text && email.description, `${emailKey(email)} is missing a field`);
    assert.ok(!keys.has(emailKey(email)), `${emailKey(email)} is in the index twice`);
    keys.add(emailKey(email));
    const href = new URL(emailHref(email), "https://docs.test");
    assert.equal(href.pathname, galleryPath);
    assert.equal(selectedEmail(gallery.emails, href.searchParams.get(emailParam)), email, `${href} shows another`);
  }
  const listed = byService(gallery.emails).flatMap(([, emails]) => emails);
  assert.deepEqual(listed.map(emailKey).sort(), [...keys].sort(), "the list leaves an email out");
});

test("the gallery's page lists the index, and no email has a page of its own", () => {
  const page = readFileSync(join(root, "content/docs/design-system/emails.mdx"), "utf8");
  assert.match(page, /^<EmailGallery \/>$/m);
  assert.match(page, /^full: true$/m, "the list and the preview need the page's room");
  assert.ok(!existsSync(join(root, "content/docs/design-system/emails")), "emails/ is back: the page lists them all");
});

test("with no email named, or one no longer sent, the gallery shows its first", () => {
  assert.equal(selectedEmail(gallery.emails, null), gallery.emails[0]);
  assert.equal(selectedEmail(gallery.emails, "identity/nothing"), gallery.emails[0]);
  assert.equal(selectedEmail([], "identity/sign-in-code"), undefined);
  assert.equal(
    emailHref({ service: "identity", id: "sign-in-code" }),
    "/design-system/emails?email=identity/sign-in-code",
  );
});

// Next's own matching (next.config.mjs's redirects), so what's tested is what the server does.
const require = createRequire(import.meta.url);
const { getPathMatch } = require("next/dist/shared/lib/router/utils/path-match.js") as {
  getPathMatch: (path: string) => (pathname: string) => Record<string, string> | false;
};
const { prepareDestination } = require("next/dist/shared/lib/router/utils/prepare-destination.js") as {
  prepareDestination: (args: {
    destination: string;
    params: Record<string, string>;
    query: Record<string, string>;
    appendParamsToQuery: boolean;
  }) => { parsedDestination: { pathname: string; query: Record<string, string> } };
};

test("an email's own path redirects to the gallery, showing it", () => {
  const match = getPathMatch(emailPathRedirect.source);
  for (const email of gallery.emails) {
    const params = match(`${galleryPath}/${email.service}/${email.id}`);
    assert.ok(params, `${galleryPath}/${emailKey(email)} isn't redirected`);
    const { parsedDestination } = prepareDestination({
      destination: emailPathRedirect.destination,
      params,
      query: {},
      appendParamsToQuery: false,
    });
    assert.equal(parsedDestination.pathname, galleryPath);
    assert.equal(parsedDestination.query[emailParam], emailKey(email));
  }
  assert.equal(emailPathRedirect.permanent, true);
  assert.equal(match(galleryPath), false, "the gallery itself isn't redirected");
  assert.equal(match(`${galleryPath}/identity/sign-in-code.md`), false, "an old page's markdown isn't an email");
});

test("search finds an email by its subject, at its link", () => {
  const email = gallery.emails.find((e) => e.service === "identity" && e.id === "sign-in-code")!;
  const records = emailRecords(gallery.emails, email.subject.split(" ").slice(-2).join(" ").toUpperCase());
  const found = records.filter((r) => r.url === emailHref(email));
  assert.deepEqual(
    found.map((r) => [r.type, r.content]),
    [
      ["page", email.name],
      ["text", email.subject],
    ],
  );
  assert.deepEqual(found[0].breadcrumbs, ["Docs", "Design system", "Emails"]);
  assert.deepEqual(emailRecords(gallery.emails, "   "), []);
  assert.deepEqual(emailRecords(gallery.emails, "zzzz-nothing"), []);
});

test("emails group by service, in order", () => {
  const groups = byService([
    { service: "identity", id: "a" },
    { service: "tenants", id: "b" },
    { service: "identity", id: "c" },
  ] as Email[]);
  assert.deepEqual(
    groups.map(([service, emails]) => [service, emails.map((e) => e.id)]),
    [
      ["identity", ["a", "c"]],
      ["tenants", ["b"]],
    ],
  );
  assert.equal(serviceTitle("identity"), "Identity");
  assert.equal(serviceTitle("ai"), "AI");
});
