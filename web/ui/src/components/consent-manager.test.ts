// The consent manager's components, rendered on the server with a store already loaded, as the page is once it has
// hydrated: no banner without a gated slot, accepting and rejecting equally prominent, gated content only once
// granted, and the Do Not Sell or Share link where it's required.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement, Fragment, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

import { createConsentStore, type ConsentOptions } from "../lib/consent.ts";

const { ConsentBanner, ConsentGate, ConsentPreferencesLink, ConsentProvider, DoNotSellLink } =
  await import("./consent-manager.tsx");

function loaded(options: Partial<ConsentOptions> = {}) {
  const store = createConsentStore({
    policyVersion: "v1",
    storage: { get: () => null, set: () => {} },
    browserGPC: () => false,
    ...options,
  });
  store.load();
  return store;
}

const render = (store: ReturnType<typeof loaded>, ...children: ReactNode[]) =>
  renderToStaticMarkup(
    createElement(ConsentProvider, {
      policyVersion: "v1",
      store,
      children: createElement(Fragment, null, ...children),
    }),
  );

test("with no gated slot on the page there's no banner and no privacy choices link", () => {
  const html = render(loaded(), createElement(ConsentBanner), createElement(ConsentPreferencesLink), "page");
  assert.equal(html, "page");
});

test("nothing shows before the visitor's choice is read, as on the server", () => {
  const store = createConsentStore({ policyVersion: "v1", storage: { get: () => null, set: () => {} } });
  store.register("analytics");
  assert.equal(render(store, createElement(ConsentBanner)), "");
});

test("the banner asks about the purposes waiting, accepting and rejecting looking the same", () => {
  const store = loaded();
  store.register("analytics");
  const html = render(store, createElement(ConsentBanner));
  const labelled = /<section aria-labelledby="([^"]+)"[^>]*><div data-slot="card"/.exec(html);
  assert.ok(labelled, html);
  assert.ok(html.includes(`<h2 id="${labelled[1]}">`), "the banner is named by its heading");
  assert.match(html, /would like to use analytics\./);
  const buttons = [...html.matchAll(/<button[^>]*class="([^"]*)"[^>]*>(Accept all|Reject all)<\/button>/g)];
  assert.equal(buttons.length, 2, html);
  assert.equal(buttons[0][1], buttons[1][1], "equally prominent");
  assert.doesNotMatch(html, /checked/, "nothing chosen for the visitor");
});

test("gated content renders only once its purpose is granted", () => {
  const store = loaded();
  const gate = createElement(ConsentGate, { purpose: "analytics", fallback: "waiting" }, "tag");
  assert.equal(render(store, gate), "waiting");
  store.grant(["analytics"], "banner");
  assert.equal(render(store, gate), "tag");
  store.withdraw();
  assert.equal(render(store, gate), "waiting");
});

test("under Global Privacy Control an advertising slot never renders", () => {
  const store = loaded({ browserGPC: () => true });
  store.acceptAll();
  assert.equal(render(store, createElement(ConsentGate, { purpose: "advertising" }, "pixel")), "");
});

test("the Do Not Sell or Share link shows with a tag that sells or shares, where it's required", () => {
  const required = loaded({ notices: ["do_not_sell_or_share_link"] });
  assert.equal(render(required, createElement(DoNotSellLink)), "");
  required.register("advertising");
  assert.match(render(required, createElement(DoNotSellLink)), />Do Not Sell or Share My Personal Information</);

  const elsewhere = loaded({ notices: ["consent_before_tracking"] });
  elsewhere.register("advertising");
  assert.equal(render(elsewhere, createElement(DoNotSellLink)), "");
});
