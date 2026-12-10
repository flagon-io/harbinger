// A connection's test result, rendered on the server: each step says how it went in words, never by its icon or color
// alone, a failed one says what to fix, one not reached says nothing it didn't check; and the live region that
// announces the result starts empty, so what fills it is said.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

const { Announce, ConnectionSteps } = await import("./connection-steps.tsx");

const steps = [
  {
    id: "signature",
    title: "Signed by your provider",
    status: "passed" as const,
    message: "It was.",
    detail: "200 · 4 ms",
  },
  {
    id: "audience",
    title: "For this workspace",
    status: "failed" as const,
    message: "It's for another audience.",
    fix: "Set the audience to https://app.example.com/sso/saml/x.",
  },
  { id: "clock", title: "On time", status: "skipped" as const, message: "Not checked: an earlier step failed." },
];

test("each step says how it went in words, with its icon hidden", () => {
  const html = renderToStaticMarkup(createElement(ConnectionSteps, { label: "The test's steps", steps }));
  assert.match(html, /^<ol aria-label="The test&#x27;s steps"/);
  const items = html.match(/<li\b[\s\S]*?<\/li>/g)!;
  assert.equal(items.length, 3);
  assert.match(items[0], /<span class="sr-only">Passed: <\/span>Signed by your provider/);
  assert.match(items[0], /200 · 4 ms/);
  assert.match(items[1], /<span class="sr-only">Failed: <\/span>For this workspace/);
  assert.match(items[1], /text-destructive">It&#x27;s for another audience\./);
  assert.match(items[1], /To fix:<\/span> <span[^>]*>Set the audience to https:\/\/app\.example\.com\/sso\/saml\/x\./);
  assert.match(items[2], /<span class="sr-only">Not checked: <\/span>On time/);
  assert.doesNotMatch(items[2], /an earlier step failed|To fix/);
  for (const item of items) {
    assert.match(item, /<svg[^>]*aria-hidden="true"/);
  }
});

test("the live region starts empty, to be filled once it's there", () => {
  assert.equal(
    renderToStaticMarkup(createElement(Announce, { text: "Single sign-on works." })),
    '<p role="status" class="sr-only"></p>',
  );
});
