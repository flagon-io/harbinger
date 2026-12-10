// The search dialog's frame and what's inside it, rendered on the server: the parts the docs' search and the product's
// command palette share. Opening, typing and the keys are the a11y suite's to drive, in a browser.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { SearchFooter, SearchResultsSkeleton, SearchRow, SearchStandIn } = await import("./search-dialog.tsx");
const { SearchCommand, SearchEmpty, SearchInput, SearchItem, SearchItemDescription, SearchItemTitle, SearchList } =
  await import("./search-command.tsx");
const { FileTextIcon } = await import("lucide-react");

const noop = () => {};
const render = (el: ReturnType<typeof createElement>) => renderToStaticMarkup(el);

test("the box's row: the box, Cancel for a phone, and Esc's hint, kept from screen readers", () => {
  const html = render(
    createElement(SearchRow, { onClose: noop, children: createElement("input", { "aria-label": "Find" }) }),
  );
  assert.match(html, /^<div class="[^"]*border-b[^"]*"><div class="min-w-0 flex-1"><input aria-label="Find"\/><\/div>/);
  assert.match(html, /<button[^>]*class="[^"]*sm:hidden[^"]*"[^>]*>Cancel<\/button>/);
  assert.match(html, /<kbd[^>]*aria-hidden="true"[^>]*>Esc<\/kbd>/);
});

test("the footer says the keys, and opening in a new tab only where the dialog can", () => {
  const plain = render(createElement(SearchFooter));
  for (const words of ["to move", "to open", "to close"]) assert.ok(plain.includes(words), words);
  assert.doesNotMatch(plain, /in a new tab/);
  assert.match(plain, /aria-label="Up"/);
  assert.match(plain, /aria-label="Enter"/);
  const mac = render(createElement(SearchFooter, { mod: "⌘" }));
  assert.match(mac, /<kbd[^>]*>⌘<\/kbd>[\s\S]*in a new tab/);
  // Only where there's a keyboard to press them with.
  assert.match(plain, /^<footer class="(?=[^"]*(?<=[" ])hidden[" ])(?=[^"]*sm:flex)/);
});

test("the stand-in's box takes what's typed, named and capped as the real one is, and says it's loading", () => {
  const html = render(
    createElement(SearchStandIn, {
      value: "web",
      onValueChange: noop,
      placeholder: "Search pages",
      label: "Search or ask",
      maxLength: 100,
      loading: "Loading",
      onClose: noop,
    }),
  );
  assert.match(html, /<input [^>]*value="web"/);
  assert.match(html, /<input [^>]*maxLength="100"/);
  assert.match(html, /<input [^>]*placeholder="Search pages"/);
  assert.match(html, /<input [^>]*aria-label="Search or ask"/);
  assert.match(html, /<span role="status" class="sr-only">Loading<\/span>/);
});

test("the skeleton is hidden from screen readers but its status", () => {
  const html = render(createElement(SearchResultsSkeleton));
  assert.match(html, /role="status"[^>]*>Searching…</);
  assert.equal(html.match(/aria-hidden="true"/g)?.length, 6);
});

test("a row is its icon's tile, its title and its line, with Enter's hint unless it can't be chosen", () => {
  const list = (hint: boolean) =>
    render(
      createElement(
        SearchCommand,
        { label: "Search" },
        createElement(SearchInput, { "aria-label": "Search" }),
        createElement(
          SearchList,
          null,
          createElement(
            SearchItem,
            { icon: FileTextIcon, value: "webhooks", hint },
            createElement(SearchItemTitle, null, "Webhooks"),
            createElement(SearchItemDescription, null, "Settings · Tell other systems"),
          ),
        ),
      ),
    );
  const html = list(true);
  assert.match(html, /data-slot="scroll-area-viewport"/);
  assert.match(html, /data-slot="command-input"[^>]*class="[^"]*text-base[^"]*sm:text-sm/);
  assert.match(html, /<span class="(?=[^"]*truncate)(?=[^"]*font-medium)[^"]*">Webhooks<\/span>/);
  assert.match(html, /<span class="(?=[^"]*truncate)(?=[^"]*text-xs)[^"]*">Settings · Tell other systems<\/span>/);
  assert.match(html, /<span class="(?=[^"]*size-8)(?=[^"]*rounded-md border)[^"]*"><svg[^>]*aria-hidden="true"/);
  assert.match(html, /data-slot="command-shortcut"/);
  assert.doesNotMatch(list(false), /data-slot="command-shortcut"/);
});

test("nothing found is a status, unless the list says what it holds another way", () => {
  assert.match(render(createElement(SearchEmpty, { title: "No results" }, "Try another word.")), /^<div role="status"/);
  const quiet = render(createElement(SearchEmpty, { title: "No results", announce: false }));
  assert.doesNotMatch(quiet, /role=/);
  assert.match(quiet, /No results/);
});
