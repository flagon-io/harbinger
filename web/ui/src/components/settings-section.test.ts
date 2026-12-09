// SettingsSection, rendered on the server: a section for what can't be undone says so in words and with a warning
// icon, never by its color alone, so danger reads for anyone and never looks like the brand.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { SettingsSection } = await import("./settings-section.tsx");

const heading = (html: string) => html.match(/<h2\b[^>]*>[\s\S]*?<\/h2>/)![0];

test("a destructive section's heading carries a warning icon beside its words, in the danger color", () => {
  const html = renderToStaticMarkup(
    createElement(SettingsSection, { id: "danger", title: "Danger zone", destructive: true, children: "…" }),
  );
  const h2 = heading(html);
  assert.match(h2, /class="[^"]*\btext-destructive\b/);
  assert.match(h2, /<svg[^>]*class="[^"]*lucide-triangle-alert[^>]*aria-hidden="true"/, h2);
  assert.match(h2, />Danger zone<\/h2>$/);
});

test("any other section's heading has no icon and no danger color", () => {
  const h2 = heading(
    renderToStaticMarkup(createElement(SettingsSection, { id: "name", title: "Name", children: "…" })),
  );
  assert.doesNotMatch(h2, /<svg|text-destructive/);
});
