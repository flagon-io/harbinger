// The product's drawings, rendered: a mock is one picture with a label, never a list a screen reader walks through,
// and its sample names stay inside it.
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

// Next.js resolves the app's "@/" alias and imports without an extension; Node needs each spelled out.
const root = new URL("../../", import.meta.url);
registerHooks({
  resolve(specifier, context, nextResolve) {
    const local = specifier.startsWith("@/")
      ? new URL(specifier.slice(2), root)
      : specifier.startsWith(".") && context.parentURL?.startsWith("file:")
        ? new URL(specifier, context.parentURL)
        : null;
    if (local && !/\.[cm]?[jt]sx?$/.test(local.pathname)) {
      for (const ext of [".tsx", ".ts"]) {
        const file = fileURLToPath(local) + ext;
        if (existsSync(file)) return { url: pathToFileURL(file).href, shortCircuit: true };
      }
    }
    return nextResolve(specifier, context);
  },
});

const { ContactsMock, AppsMock, IsolationDrawing } = await import("./mocks.tsx");

for (const [name, Mock] of [
  ["contacts", ContactsMock],
  ["apps", AppsMock],
] as const) {
  test(`the ${name} mock is a picture with a label, dark whatever the theme`, () => {
    const html = renderToStaticMarkup(createElement(Mock));
    assert.match(html, /^<div role="img" aria-label="A drawing of [^"]+" class="dark /);
    assert.equal(html.match(/role="img"/g)?.length, 1, "one picture, nothing inside it named again");
  });
}

// The site is drawn in the palette alone, neutral and the brand's green: an agent's note is a neutral band with the
// green's icon, never another color.
test("the contacts mock shows an agent's note in the site's palette, acting for someone", () => {
  const html = renderToStaticMarkup(createElement(ContactsMock));
  assert.match(html, /class="[^"]*bg-muted[^"]*"><svg[^>]*text-primary[^>]*>.*?An agent added a note to Mara Ellis</);
  assert.doesNotMatch(html, /\b(bg|text|border)-agent\b/);
  assert.match(html, />Acting for Priya Raman, with her permissions</);
});

test("the apps mock shows the suite's own apps, never one it doesn't have", () => {
  const html = renderToStaticMarkup(createElement(AppsMock));
  for (const name of ["Pipeline", "Support desk", "Projects", "Invoicing", "Inventory", "Your own app"]) {
    assert.ok(html.includes(`>${name}<`), name);
  }
});

test("a workspace's isolation is drawn as the 404 another workspace's record gets", () => {
  assert.match(renderToStaticMarkup(createElement(IsolationDrawing)), />404<\/span>/);
});
