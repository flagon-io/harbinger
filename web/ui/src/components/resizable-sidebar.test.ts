// The resizable sidebar, rendered on the server as a page is: the width from the cookie is in the first HTML, so the
// sidebar is drawn at it with no shift once the page hydrates, and the handle is a separator a keyboard can reach.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToString } from "react-dom/server";

import "../testing/tsx.ts";

const { ResizableSidebarProvider, SidebarResizeHandle } = await import("./resizable-sidebar.tsx");
const { Sidebar } = await import("./ui/sidebar.tsx");

const render = (defaultWidth?: number, defaultOpen = true) =>
  renderToString(
    createElement(ResizableSidebarProvider, {
      defaultWidth,
      defaultOpen,
      children: createElement(Sidebar, { collapsible: "icon", children: createElement(SidebarResizeHandle) }),
    }),
  );

test("a chosen width is the sidebar's --sidebar-width from the first HTML", () => {
  const html = render(320);
  assert.match(html, /data-slot="sidebar-wrapper"[^>]*style="[^"]*--sidebar-width:320px/);
});

test("with no width chosen, shadcn's own default stands", () => {
  const html = render(undefined);
  assert.match(html, /--sidebar-width:16rem/);
  assert.doesNotMatch(html, /--sidebar-width:\d+px/);
});

test("the handle is a focusable vertical separator with its value and bounds", () => {
  const html = render(320);
  const handle = /<div[^>]*role="separator"[^>]*>/.exec(html)?.[0] ?? "";
  assert.ok(handle, html);
  for (const attr of [
    'aria-orientation="vertical"',
    'aria-label="Resize sidebar"',
    'aria-valuenow="320"',
    'aria-valuemin="208"',
    'aria-valuemax="416"',
    'aria-valuetext="320 pixels wide"',
    'tabindex="0"',
  ]) {
    assert.ok(handle.includes(attr), `${attr} in ${handle}`);
  }
});

test("collapsed, the handle says so, and still holds the width it opens to", () => {
  const html = render(300, false);
  const handle = /<div[^>]*role="separator"[^>]*>/.exec(html)?.[0] ?? "";
  assert.ok(handle.includes('aria-valuetext="Collapsed"'), handle);
  assert.ok(handle.includes('aria-valuenow="300"'), handle);
});

test("the handle outside its provider says what's missing", () => {
  assert.throws(() => renderToString(createElement(SidebarResizeHandle)), /ResizableSidebarProvider/);
});
