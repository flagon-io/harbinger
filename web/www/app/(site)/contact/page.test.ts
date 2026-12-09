// The contact page, rendered: what has no other place to go is written to the general address.
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

// Next.js resolves the app's "@/" alias, imports without an extension and its own entry points ("next/link"); Node
// needs each spelled out.
const root = new URL("../../../", import.meta.url);
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (/^next\/[\w-]+$/.test(specifier)) return nextResolve(`${specifier}.js`, context);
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

const { default: Contact } = await import("./page.tsx");
const { contactEmail } = await import("../../../lib/marketing.ts");
const html = renderToStaticMarkup(createElement(Contact));

test("the contact page gives the general address, and no address is still to come", () => {
  assert.equal(contactEmail, "hey@useharbinger.com");
  const address = contactEmail.replaceAll(".", "\\.");
  assert.match(html, new RegExp(`<a href="mailto:${address}"[^>]*>${address}</a>`));
  assert.doesNotMatch(html, /hello@/);
  assert.doesNotMatch(html, /on its way/);
});
