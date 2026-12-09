# Fumadocs

This site is built with [Fumadocs](https://fumadocs.dev) on Next.js. The APIs and conventions of Fumadocs may differ from your training data, so check its docs for the task at hand:

- Writing pages: https://fumadocs.dev/docs/next/markdown.md
- Organizing pages and folders: https://fumadocs.dev/docs/next/page-conventions.md
- Customizing the UI: https://fumadocs.dev/docs/next/guides/customize-ui.md
- Changing the theme and colors: https://fumadocs.dev/docs/ui/theme.md
- Upgrading Fumadocs: https://fumadocs.dev/docs/next/upgrade.md
- Other tasks: https://fumadocs.dev/llms.txt lists every docs page.

## Diagrams

A diagram is an SVG file, never ASCII art or box-drawing characters. It lives beside the doc
(`docs/<section>/diagrams/<name>.svg`) and goes in on a line of its own, as an image with alt text:
`![What it shows](diagrams/<name>.svg)`. GitHub shows it as an image; this site draws its markup into the page
(`lib/remark-repo-diagrams.ts`), so its text stays text and it follows the theme toggle. Copy
`docs/engineering/diagrams/the-shape.svg`: a `<title>` and a `<desc>`, a `viewBox`, the class `hb-diagram`, and ids
unique to the diagram.

How it looks lives in one place, `app/diagrams.css`. Each SVG carries a copy of it as its `<style>`, so it draws alone
on GitHub or opened directly; the site leaves that copy out as it draws the SVG in, since its Content-Security-Policy
refuses a style element without the page's nonce, and reads `app/diagrams.css` instead. So a diagram styles itself only
through that file's classes: no `style` attributes, no rules of its own. To add a class, add its rule there and paste
the file into every diagram's `<style>`; the tests fail on a copy that differs, or a class without a rule.

The page sizes it: as wide as the text, at its `viewBox`'s proportions, framed. Below 36rem it stops shrinking and
scrolls inside its frame, never the page, with a shadow at the edge and a line saying so. So draw it on a `viewBox` 640
wide, with no text under 12px: at 36rem, its smallest text is still about 11px.

**Color** comes only from the site's tokens, with the brand's values as fallbacks for when it's shown alone, and each
has one role:

- `foreground` and `muted-foreground`: text, and every line that isn't one of the two paths below.
- `background`, `card`, `muted` and `border`: the canvas, boxes, groups and their outlines.
- `brand`, the acid signal: the primary path (a person's request through the product), and nothing else. One path,
  or one highlight, per diagram.
- `agent`, ice: anything an agent does (its client, its path, the MCP server). The site has no `--agent` token yet,
  so its fallback draws it everywhere until the design system adds one.

**Shape** says what a thing is. Outermost first: the canvas (`canvas`, left clear on the site, which frames it); a
region of the network (`region`, dashed, as the private network is), named in an `eyebrow`; a group such as one process
(`group`), named by a pill on its outline (`tag`); a band inside it (`band`); and a box (`box`, `box more` for "and
more", `box agent`). A public host is a `tag` on the region's outline, where its path crosses in. Glyphs (`glyph`) are
small line drawings: a browser, an agent's spark, a database's cylinder.

**Lines** say how a call travels, by their dash, and whose it is, by their color: `edge` is solid, over HTTPS;
`edge private` is dashed, on the private network; `edge inproc` is dotted, within one process; add `primary` or `agent`
for the two paths. Each ends in a `head` of the same color, drawn as a path (no markers), touching the box it reaches.
Draw groups before lines and boxes after, so a line runs over a group into the box it reaches. A line's label is a
short `note` beside it, never across it, and the diagram ends with a key to the dashes and colors it uses.

<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

<!-- BEGIN:nextjs-agent-upgrade -->

## Next.js upgrade reminders

Upgrade reminders emitted by this project's installed Next.js CLI during `next dev` or `next build` are part of the `experimental.agentUpgrade` workflow. Follow these reminders' instructions while respecting user instructions declining upgrades.

<!-- END:nextjs-agent-upgrade -->
