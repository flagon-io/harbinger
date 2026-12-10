// The bar along the window's top while a page changes: which navigations start it, and that it always goes.
import assert from "node:assert/strict";
import { mock, test } from "node:test";

import {
  type BarElement,
  fadeMs,
  fillMs,
  giveUpAfterMs,
  NavigationProgress,
  navigationEvent,
  navigationKind,
  onRouterTransitionStart,
  showAfterMs,
} from "./navigation-progress.ts";

const here = "https://app.example.com/acme/records?view=open#top";

// Next.js's Link hands the browser every click that isn't its own before any navigation starts: a modifier key or a
// middle click, a download, a target other than this tab, another site. So the bar meets only the navigations the
// router makes, and tells apart the ones that change the page.
test("a link to another page starts it, wherever on the site and however it's written", () => {
  for (const to of [
    "/acme/members",
    "members",
    "../",
    "/acme/records?view=closed",
    "/acme/records",
    "?view=closed",
    "https://app.example.com/acme/members#invite",
  ]) {
    assert.equal(navigationKind(here, to), "start", to);
  }
});

test("a link to a part of this page, or to this page, settles it instead", () => {
  for (const to of ["#bottom", "#", "/acme/records?view=open", "?view=open", here, "/acme/records?view=open#top"]) {
    assert.equal(navigationKind(here, to), "settle", to);
  }
});

test("a link to another site, or another of the install's hosts, leaves it alone", () => {
  for (const to of ["https://example.org/", "https://docs.example.com/acme/records", "http://app.example.com/"]) {
    assert.equal(navigationKind(here, to), "ignore", to);
  }
});

test("back and forward start it from the page the router last committed, not the address the browser moved to", () => {
  assert.equal(navigationKind(here, "https://app.example.com/acme/members"), "start");
  assert.equal(
    navigationKind("https://app.example.com/acme/members", "https://app.example.com/acme/members"),
    "settle",
  );
});

test("Next.js's hook tells the window where the navigation goes", () => {
  const target = new EventTarget();
  const seen: string[] = [];
  target.addEventListener(navigationEvent, (e) => seen.push((e as CustomEvent<string>).detail));
  const saved = globalThis.window;
  globalThis.window = target as Window & typeof globalThis;
  try {
    onRouterTransitionStart("/acme/members");
  } finally {
    globalThis.window = saved;
  }
  assert.deepEqual(seen, ["/acme/members"]);
});

/** A bar and its progress, on timers the test moves. */
function bar(t: { mock: typeof mock }) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const element: BarElement = { dataset: {}, offsetWidth: 0 };
  return { element, progress: new NavigationProgress(element), tick: (ms: number) => t.mock.timers.tick(ms) };
}

test("it waits a moment before showing, so a quick navigation never flashes it", (t) => {
  const { element, progress, tick } = bar(t);
  assert.equal(element.dataset.state, "idle");
  progress.start();
  tick(showAfterMs - 1);
  assert.equal(element.dataset.state, "idle");
  progress.settle();
  tick(giveUpAfterMs * 2);
  assert.equal(element.dataset.state, "idle", "a navigation done before the moment never showed it");
});

test("a slow navigation shows it, then it fills, fades and hides once the page has rendered", (t) => {
  const { element, progress, tick } = bar(t);
  progress.start();
  tick(showAfterMs);
  assert.equal(element.dataset.state, "loading");
  tick(5_000);
  assert.equal(element.dataset.state, "loading", "still trickling while the page loads");
  progress.settle();
  assert.equal(element.dataset.state, "done");
  tick(fillMs);
  assert.equal(element.dataset.state, "fading");
  tick(fadeMs);
  assert.equal(element.dataset.state, "idle");
});

test("a navigation started mid-way carries the bar on, and one settled twice still hides", (t) => {
  const { element, progress, tick } = bar(t);
  progress.start();
  tick(showAfterMs);
  progress.start();
  assert.equal(element.dataset.state, "loading", "the second navigation keeps the bar going, not restarting it");
  progress.settle();
  progress.settle();
  tick(fillMs);
  tick(fadeMs);
  assert.equal(element.dataset.state, "idle");
});

test("a navigation started while it fades shows it again from the start", (t) => {
  const { element, progress, tick } = bar(t);
  progress.start();
  tick(showAfterMs);
  progress.settle();
  tick(fillMs);
  assert.equal(element.dataset.state, "fading");
  progress.start();
  assert.equal(element.dataset.state, "idle");
  tick(showAfterMs);
  assert.equal(element.dataset.state, "loading");
});

test("a navigation that never says it's over still clears it", (t) => {
  const { element, progress, tick } = bar(t);
  progress.start();
  for (const ms of [showAfterMs, giveUpAfterMs, fillMs, fadeMs]) tick(ms);
  assert.equal(element.dataset.state, "idle");
});

test("a reset hides it at once and cancels what was coming", (t) => {
  const { element, progress, tick } = bar(t);
  progress.start();
  tick(showAfterMs);
  progress.reset();
  assert.equal(element.dataset.state, "idle");
  tick(giveUpAfterMs * 2);
  assert.equal(element.dataset.state, "idle");
});
