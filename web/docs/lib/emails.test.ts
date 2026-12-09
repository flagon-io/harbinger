import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { byService, type Email, emailHref, plainTextDocument, plainTextHeight, serviceTitle } from "./emails.ts";

const root = join(import.meta.dirname, "..");
const gallery = JSON.parse(readFileSync(join(root, "generated/emails/index.json"), "utf8")) as { emails: Email[] };

test("a plain-text email's document escapes its text and keeps its lines", () => {
  const doc = plainTextDocument('Code <b>1</b> & "more"\n\nNext', "light");
  assert.match(doc, /Code &lt;b&gt;1&lt;\/b&gt; &amp; &quot;more&quot;\n\nNext<\/body>/);
  assert.doesNotMatch(doc, /<b>/);
  assert.match(doc, /white-space:pre-wrap/);
  assert.match(doc, /content="light"/);
  assert.match(plainTextDocument("x", "dark"), /content="dark"/);
});

test("a plain-text email is taller on a phone, and as tall as its lines", () => {
  const text = `${"word ".repeat(60)}\n\nShort.\n`;
  assert.ok(plainTextHeight(text, 375) > plainTextHeight(text, 640));
  assert.equal(plainTextHeight("One.\n", 640), 2 * 24 + 2 * 24);
  assert.equal(plainTextHeight("One.\n\nTwo.\n", 640), 2 * 24 + 4 * 24);
});

test("every email in the gallery has its page, under its service", () => {
  assert.ok(gallery.emails.length > 0, "the gallery is empty");
  for (const email of gallery.emails) {
    assert.ok(email.subject && email.text && email.description, `${email.service}/${email.id} is missing a field`);
    const page = join(root, "content/docs", `${emailHref(email).slice(1)}.mdx`);
    assert.ok(existsSync(page), `${emailHref(email)} has no page: run make generate`);
  }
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
});
