// Every place we override shadcn, and the shadcn behavior it works around. shadcn's files are never edited, so
// updating them is `shadcn add --all --overwrite` and nothing of ours is lost. This test is the other half: each
// override names what in shadcn's files made it necessary, and when an update changes that (shadcn fixed it, or moved
// it), the override's canary fails and names the override to look at. If shadcn now does what ours did, delete ours and
// its entry here; if it only moved, update the pattern. docs/design/shadcn.md says how an update goes.
//
// An override is marked where it lives with `shadcn override: <id>`: in a comment over its rules in our CSS, or in the
// doc comment of the component of ours that wraps shadcn's. Every marker has an entry here and every entry a marker,
// and a rule in our CSS that reaches into shadcn's components (a data-slot selector) must sit under a marker.
import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const src = import.meta.dirname;
const read = (path: string) => readFileSync(join(src, path), "utf8");

type Canary = { file: string; has?: RegExp; lacks?: RegExp; because: string };
type Override = { id: string; ours: string; canaries: Canary[] };

const overrides: Override[] = [
  {
    id: "pointer-cursor",
    ours: "styles/globals.css",
    canaries: [
      { file: "components/ui/button.tsx", lacks: /cursor-pointer/, because: "a button doesn't show the pointer" },
      { file: "components/ui/dropdown-menu.tsx", has: /cursor-default/, because: "menu items set the default cursor" },
    ],
  },
  {
    id: "solid-danger",
    ours: "styles/globals.css",
    canaries: [
      { file: "components/ui/button.tsx", has: /bg-destructive\/10/, because: "danger is text on its own tint" },
      { file: "components/ui/badge.tsx", has: /bg-destructive\/10/, because: "danger is text on its own tint" },
    ],
  },
  {
    id: "button-shape",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/button.tsx",
        has: /cva\(\s*"group\/button /,
        because: "every button carries group/button, the class our shape matches",
      },
      { file: "components/ui/button.tsx", has: /\brounded-md\b/, because: "a button's corners are rounded" },
      {
        file: "components/ui/button-group.tsx",
        has: /rounded-r-none/,
        because: "a group squares its buttons' inner corners itself, which a cut corner would undo",
      },
    ],
  },
  {
    id: "marketing-cta",
    ours: "components/cta.tsx",
    canaries: [
      {
        file: "components/ui/button.tsx",
        has: /lg: "h-10 /,
        because: "the largest button is 40 pixels, under a finger's 44",
      },
      {
        file: "components/ui/button.tsx",
        has: /cva\(\s*"[^"]*\bborder border-transparent\b/,
        because: "a button's border is a transparent hairline, too faint to outline a call to action",
      },
    ],
  },
  {
    id: "cta-edge",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/button.tsx",
        has: /focus-visible:ring-3/,
        because: "the focus ring is a box-shadow, which the edge's box-shadow has to keep",
      },
      {
        file: "components/ui/button.tsx",
        has: /active:not-aria-\[haspopup\]:translate-y-px/,
        because: "a pressed button nudges a pixel down, which the edge's press replaces",
      },
    ],
  },
  {
    id: "field-shape",
    ours: "styles/globals.css",
    canaries: [
      { file: "components/ui/input.tsx", has: /\brounded-md\b/, because: "an input's corners are the menus' step" },
      {
        file: "components/ui/textarea.tsx",
        has: /\brounded-md\b/,
        because: "a textarea's corners are the menus' step",
      },
      {
        file: "components/ui/select.tsx",
        has: /data-slot="select-trigger"[\s\S]*?\brounded-md\b/,
        because: "a select's trigger's corners are the menus' step",
      },
      {
        file: "components/ui/native-select.tsx",
        has: /\brounded-md\b/,
        because: "a native select's corners are the menus' step",
      },
      {
        file: "components/ui/input-group.tsx",
        has: /group\/input-group [^"]*\brounded-md\b/,
        because: "an input group's corners are the menus' step",
      },
      {
        file: "components/ui/combobox.tsx",
        has: /data-slot="combobox-chips"[\s\S]*?\brounded-md\b/,
        because: "a combobox's chips' corners are the menus' step",
      },
      {
        file: "components/ui/input-otp.tsx",
        has: /first:rounded-l-md[^"]*last:rounded-r-md/,
        because: "a one-time code's row rounds only its outer slots' corners",
      },
      { file: "components/ui/badge.tsx", has: /\brounded-4xl\b/, because: "a badge is a pill" },
    ],
  },
  {
    id: "checkbox-indeterminate",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/checkbox.tsx",
        lacks: /indeterminate/,
        because: "a partly checked checkbox looks unchecked, with a check",
      },
    ],
  },
  {
    id: "trace-contrast",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/trace.tsx",
        has: /text-muted-foreground\/70/,
        because: "a step's description is dimmed under AA",
      },
      {
        file: "components/ui/trace.tsx",
        has: /data-\[status=pending\]:opacity-60/,
        because: "a waiting step is dimmed under AA",
      },
    ],
  },
  {
    id: "command-input-height",
    ours: "styles/globals.css",
    canaries: [{ file: "components/ui/command.tsx", has: /h-8!/, because: "the palette's search box is shorter" }],
  },
  {
    id: "search-dialog-overlay",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/dialog.tsx",
        has: /supports-backdrop-filter:backdrop-blur-xs/,
        because: "the dialog's overlay blurs the page behind it",
      },
    ],
  },
  {
    id: "search-dialog-input",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/command.tsx",
        has: /data-slot="command-input-wrapper" className="p-1 pb-0"/,
        because: "the palette's search box is padded inside its list",
      },
      {
        file: "components/ui/command.tsx",
        has: /<InputGroup className="[^"]*border-input\/30 bg-input\/30/,
        because: "the palette's search box is a filled, bordered field",
      },
    ],
  },
  {
    id: "scroll-area-thumb",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/scroll-area.tsx",
        has: /data-slot="scroll-area-thumb"\s+className="[^"]*\bbg-border\b/,
        because: "the thumb is the border's color, not the scrollbars'",
      },
    ],
  },
  {
    id: "sidebar-resize",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/sidebar.tsx",
        has: /transition-\[width\] duration-200/,
        because: "the sidebar's gap eases every change of its width",
      },
      {
        file: "components/ui/sidebar.tsx",
        has: /transition-\[left,right,width\] duration-200/,
        because: "the sidebar eases every change of its width",
      },
      {
        file: "components/ui/sidebar.tsx",
        has: /transition-\[width,height,padding\]/,
        because: "the sidebar's rows ease as it collapses or opens",
      },
    ],
  },
  {
    id: "title-face",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/dialog.tsx",
        has: /data-slot="dialog-title"\s+className=\{cn\("leading-none font-medium"/,
        because: "a dialog's title is the text's face at a medium weight",
      },
      {
        file: "components/ui/empty.tsx",
        has: /"text-lg font-medium tracking-tight"/,
        because: "an empty state's title is the text's face at a medium weight",
      },
    ],
  },
  {
    id: "sidebar-collapsed-label",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/sidebar.tsx",
        has: /group-data-\[collapsible=icon\]:-mt-8 group-data-\[collapsible=icon\]:opacity-0/,
        because: "a collapsed sidebar's group label is faded out over its group's first row",
      },
      {
        file: "components/ui/sidebar.tsx",
        lacks: /group-data-\[collapsible=icon\]:pointer-events-none/,
        because: "that hidden label still takes the pointer",
      },
    ],
  },
  {
    id: "tile-colors",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/dropdown-menu.tsx",
        has: /focus:\*\*:text-accent-foreground/,
        because: "a highlighted menu item colors everything inside it with the accent's foreground",
      },
      {
        file: "components/ui/select.tsx",
        has: /focus:\*\*:text-accent-foreground/,
        because: "a highlighted option colors everything inside it with the accent's foreground",
      },
      {
        file: "components/ui/combobox.tsx",
        has: /data-highlighted:\*\*:text-accent-foreground/,
        because: "a highlighted combobox item colors everything inside it with the accent's foreground",
      },
    ],
  },
  {
    id: "menu-spacing",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/dropdown-menu.tsx",
        has: /rounded-sm px-2 py-1\.5 text-sm/,
        because: "a menu's row is 32 pixels, 8 inside its edges",
      },
      {
        file: "components/ui/dropdown-menu.tsx",
        has: /bg-popover p-1 /,
        because: "a menu's frame is 4 pixels",
      },
      {
        file: "components/ui/dropdown-menu.tsx",
        has: /-mx-1 my-1 h-px/,
        because: "a separator has 4 pixels above and below",
      },
      {
        file: "components/ui/select.tsx",
        has: /rounded-sm py-1\.5 pr-8 pl-2 text-sm/,
        because: "a select's option is 32 pixels, 8 inside its start",
      },
      {
        file: "components/ui/combobox.tsx",
        has: /overscroll-contain p-1 /,
        because: "a combobox's list has a 4-pixel frame",
      },
    ],
  },
  {
    id: "code-block-frame",
    ours: "styles/globals.css",
    canaries: [
      {
        file: "components/ui/code-block.tsx",
        has: /group\/code-block relative [^"]*\brounded-lg\b/,
        because: "a code block's corners are rounded",
      },
      {
        file: "components/ui/code-block.tsx",
        has: /border border-input text-foreground [^"]*dark:bg-input\/30/,
        because: "a code block is edged and tinted like a field",
      },
      {
        file: "components/ui/code-block.tsx",
        has: /data-slot="code-block-header"[\s\S]*?"flex min-w-0 shrink-0 items-center gap-2 px-4 pt-4 /,
        because: "the header is padding over the code, not a band of its own",
      },
      {
        file: "components/ui/code-block.tsx",
        has: /data-slot="code-block-title"[\s\S]*?truncate font-sans text-sm font-medium text-foreground/,
        because: "the title is in the text's face, as a sentence",
      },
    ],
  },
  {
    id: "brand-syntax",
    ours: "components/code.tsx",
    canaries: [
      {
        file: "lib/highlighter.tsx",
        has: /themes: \{ light: "github-light", dark: "github-dark" \}/,
        because: "the highlighter colors code with a generic editor theme",
      },
    ],
  },
  {
    id: "input-otp-nonce",
    ours: "components/input-otp.tsx",
    canaries: [
      { file: "components/ui/input-otp.tsx", lacks: /nonce/, because: "input-otp's style element gets no nonce" },
    ],
  },
  {
    id: "chart-style-nonce",
    ours: "components/chart.tsx",
    canaries: [
      { file: "components/ui/chart.tsx", has: /<style/, because: "series colors go in a style element" },
      { file: "components/ui/chart.tsx", lacks: /nonce/, because: "that style element gets no nonce" },
    ],
  },
];

// Ours: every CSS file of the styles and of each brand, and every component of ours.
const ourCss = ["styles", "themes"].flatMap((dir) =>
  existsSync(join(src, dir))
    ? readdirSync(join(src, dir))
        .filter((f) => f.endsWith(".css"))
        .map((f) => `${dir}/${f}`)
    : [],
);
const ourComponents = readdirSync(join(src, "components"))
  .filter((f) => /\.tsx?$/.test(f) && !f.includes(".test."))
  .map((f) => `components/${f}`);
const marker = /shadcn override: ([a-z0-9-]+)/g;

for (const o of overrides) {
  for (const c of o.canaries) {
    test(`${o.id}: shadcn's ${c.file} still ${c.because}`, () => {
      const text = read(c.file);
      const ok = c.has ? c.has.test(text) : !c.lacks!.test(text);
      assert.ok(
        ok,
        `shadcn's ${c.file} changed: it no longer holds that ${c.because}. If it now does what our override ` +
          `"${o.id}" (${o.ours}) does, delete ours and its entry in shadcn-overrides.test.ts; if it only moved, ` +
          `update the pattern.`,
      );
    });
  }
}

test("every override is marked where it lives, and every marker has an entry", () => {
  const found = new Map<string, string[]>();
  for (const file of [...ourCss, ...ourComponents]) {
    for (const [, id] of read(file).matchAll(marker)) found.set(id, [...(found.get(id) ?? []), file]);
  }
  for (const o of overrides) {
    assert.deepEqual(found.get(o.id), [o.ours], `"${o.id}" should be marked once, in ${o.ours}`);
  }
  const known = new Set(overrides.map((o) => o.id));
  for (const id of found.keys()) assert.ok(known.has(id), `"${id}" is marked but has no entry here`);
});

test("every rule of ours that reaches into shadcn's components sits under a marker", () => {
  for (const file of ourCss) {
    // Each comment and the rules after it, up to the next comment.
    for (const [, comment, rules] of read(file).matchAll(/\/\*([\s\S]*?)\*\/([\s\S]*?)(?=\/\*|$)/g)) {
      if (/data-slot=/.test(rules)) {
        assert.match(comment, /shadcn override: /, `${file}: a rule on a data-slot needs a marker: ${rules.trim()}`);
      }
    }
  }
});
