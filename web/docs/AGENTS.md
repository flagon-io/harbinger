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
the file into every diagram's `<style>`; the tests fail on a copy that differs, or a class without a rule. Its colors
are the site's tokens, with the same values as fallbacks for when it's shown alone.

The page sizes it: as wide as the text, at its `viewBox`'s proportions, framed. Below 36rem it stops shrinking and
scrolls inside its frame, never the page, so draw it to read at that width.

<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

<!-- BEGIN:nextjs-agent-upgrade -->

## Next.js upgrade reminders

Upgrade reminders emitted by this project's installed Next.js CLI during `next dev` or `next build` are part of the `experimental.agentUpgrade` workflow. Follow these reminders' instructions while respecting user instructions declining upgrades.

<!-- END:nextjs-agent-upgrade -->
