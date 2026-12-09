import assert from "node:assert/strict";
import { test } from "node:test";

import {
  clampSidebarWidth,
  cookieValue,
  DOUBLE_CLICK_MS,
  dragResult,
  keyResult,
  parseSidebarWidth,
  ResizeGesture,
  SIDEBAR_COLLAPSE_BELOW,
  SIDEBAR_WIDTH_COOKIE,
  SIDEBAR_WIDTH_DEFAULT,
  SIDEBAR_WIDTH_MAX,
  SIDEBAR_WIDTH_MIN,
  SIDEBAR_WIDTH_STEP,
  SIDEBAR_WIDTH_STEP_LARGE,
  sidebarWidthCookie,
} from "./sidebar-width.ts";

test("a width is kept within the bounds, in whole pixels", () => {
  assert.equal(clampSidebarWidth(300), 300);
  assert.equal(clampSidebarWidth(300.6), 301);
  assert.equal(clampSidebarWidth(0), SIDEBAR_WIDTH_MIN);
  assert.equal(clampSidebarWidth(-50), SIDEBAR_WIDTH_MIN);
  assert.equal(clampSidebarWidth(5000), SIDEBAR_WIDTH_MAX);
  assert.equal(clampSidebarWidth(Number.NaN), SIDEBAR_WIDTH_DEFAULT);
  assert.equal(clampSidebarWidth(Number.POSITIVE_INFINITY), SIDEBAR_WIDTH_DEFAULT);
});

test("the cookie gives a width, clamped, or none for anything but a plain whole number", () => {
  assert.equal(parseSidebarWidth("300"), 300);
  assert.equal(parseSidebarWidth(" 320 "), 320);
  assert.equal(parseSidebarWidth("10"), SIDEBAR_WIDTH_MIN);
  assert.equal(parseSidebarWidth("99999"), SIDEBAR_WIDTH_MAX);
  for (const value of [undefined, "", "abc", "300px", "-300", "3e2", "30.5", "0x12c", "300;", "999999"]) {
    assert.equal(parseSidebarWidth(value), undefined, String(value));
  }
});

test("the cookie keeps a width a year, and forgets it at once", () => {
  const kept = sidebarWidthCookie(320);
  assert.match(kept, new RegExp(`^${SIDEBAR_WIDTH_COOKIE}=320; `));
  assert.match(kept, /path=\//);
  assert.match(kept, /max-age=31536000/);
  assert.match(sidebarWidthCookie(9000), new RegExp(`^${SIDEBAR_WIDTH_COOKIE}=${SIDEBAR_WIDTH_MAX};`));
  assert.match(sidebarWidthCookie(undefined), new RegExp(`^${SIDEBAR_WIDTH_COOKIE}=; .*max-age=0`));
  // What it writes, the server reads back.
  assert.equal(parseSidebarWidth(kept.split(";")[0].split("=")[1]), 320);
});

test("a drag below the threshold collapses it; above, it's a width within the bounds", () => {
  assert.deepEqual(dragResult(SIDEBAR_COLLAPSE_BELOW - 1), { collapsed: true });
  assert.deepEqual(dragResult(40), { collapsed: true });
  assert.deepEqual(dragResult(SIDEBAR_COLLAPSE_BELOW), { collapsed: false, width: SIDEBAR_WIDTH_MIN });
  assert.deepEqual(dragResult(300), { collapsed: false, width: 300 });
  assert.deepEqual(dragResult(1000), { collapsed: false, width: SIDEBAR_WIDTH_MAX });
});

test("arrows move it a step, Shift a larger one, never past the bounds", () => {
  const open = { width: 300, open: true };
  assert.deepEqual(keyResult("ArrowRight", open), { action: "resize", width: 300 + SIDEBAR_WIDTH_STEP });
  assert.deepEqual(keyResult("ArrowLeft", open), { action: "resize", width: 300 - SIDEBAR_WIDTH_STEP });
  assert.deepEqual(keyResult("ArrowRight", { ...open, shift: true }), {
    action: "resize",
    width: 300 + SIDEBAR_WIDTH_STEP_LARGE,
  });
  assert.deepEqual(keyResult("ArrowRight", { width: SIDEBAR_WIDTH_MAX, open: true }), {
    action: "resize",
    width: SIDEBAR_WIDTH_MAX,
  });
  assert.deepEqual(keyResult("ArrowLeft", { width: SIDEBAR_WIDTH_MIN, open: true }), {
    action: "resize",
    width: SIDEBAR_WIDTH_MIN,
  });
});

test("Home and End go to the narrowest and the widest; Enter toggles; other keys do nothing", () => {
  const open = { width: 300, open: true };
  assert.deepEqual(keyResult("Home", open), { action: "resize", width: SIDEBAR_WIDTH_MIN });
  assert.deepEqual(keyResult("End", open), { action: "resize", width: SIDEBAR_WIDTH_MAX });
  assert.deepEqual(keyResult("Enter", open), { action: "toggle" });
  assert.deepEqual(keyResult("Enter", { ...open, open: false }), { action: "toggle" });
  for (const key of ["a", "Tab", "Escape", "ArrowUp", "ArrowDown", " "]) {
    assert.equal(keyResult(key, open), null, key);
  }
});

test("collapsed, an outward arrow opens it at its width, and an inward one does nothing", () => {
  const collapsed = { width: 300, open: false };
  assert.deepEqual(keyResult("ArrowRight", collapsed), { action: "resize", width: 300 });
  assert.equal(keyResult("ArrowLeft", collapsed), null);
});

test("on the right, the arrows are mirrored", () => {
  const right = { width: 300, open: true, side: "right" as const };
  assert.deepEqual(keyResult("ArrowLeft", right), { action: "resize", width: 300 + SIDEBAR_WIDTH_STEP });
  assert.deepEqual(keyResult("ArrowRight", right), { action: "resize", width: 300 - SIDEBAR_WIDTH_STEP });
});

test("a press that doesn't move is a click; one that moves past the threshold is a drag", () => {
  const g = new ResizeGesture();
  g.down(100);
  assert.equal(g.move(102), false, "within the threshold");
  assert.equal(g.move(98), false);
  assert.equal(g.up(1000), "click");

  g.down(100);
  assert.equal(g.move(110), true);
  assert.equal(g.move(101), true, "once a drag, still a drag back near where it started");
  assert.equal(g.isDragging, true);
  assert.equal(g.up(1100), "drag");
  assert.equal(g.isDragging, false);
});

test("two clicks close together are a double-click; further apart, two clicks", () => {
  const g = new ResizeGesture();
  g.down(100);
  assert.equal(g.up(1000), "click");
  g.down(100);
  assert.equal(g.up(1000 + DOUBLE_CLICK_MS), "double-click");
  // A third, right after, starts again: a click.
  g.down(100);
  assert.equal(g.up(1000 + DOUBLE_CLICK_MS + 10), "click");
  g.down(100);
  assert.equal(g.up(1000 + DOUBLE_CLICK_MS * 3), "click");
});

test("a drag between two clicks breaks the double-click; a cancelled press is nothing", () => {
  const g = new ResizeGesture();
  g.down(100);
  assert.equal(g.up(1000), "click");
  g.down(100);
  g.move(150);
  assert.equal(g.up(1050), "drag");
  g.down(100);
  assert.equal(g.up(1100), "click");

  g.down(100);
  g.move(150);
  g.cancel();
  assert.equal(g.isDragging, false);
  assert.equal(g.up(1200), null, "nothing was pressed");
  assert.equal(g.move(200), false);
});

test("a cookie's value is found by its whole name, as written; one that isn't there is undefined", () => {
  const cookies = "theme=dark; sidebar_state=false; sidebar_width=320";
  assert.equal(cookieValue(cookies, "sidebar_state"), "false");
  assert.equal(cookieValue(cookies, SIDEBAR_WIDTH_COOKIE), "320");
  assert.equal(cookieValue("sidebar_state=true", "sidebar_state"), "true");
  assert.equal(cookieValue("xsidebar_state=false; sidebar_stately=1", "sidebar_state"), undefined);
  assert.equal(cookieValue("", "sidebar_state"), undefined);
  assert.equal(cookieValue("sidebar_width=", SIDEBAR_WIDTH_COOKIE), "");
});
