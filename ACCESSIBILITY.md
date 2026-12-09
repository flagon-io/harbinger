# Accessibility

We want everyone to be able to use Harbinger, whatever they use to get around a screen: a keyboard, a screen reader,
magnification, a phone, or a mouse. We aim for [WCAG 2.2](https://www.w3.org/TR/WCAG22/) level AA. That's our target,
not a claim of conformance: no one has audited Harbinger against it yet.

## What this covers

- The product: the site and the app at [useharbinger.com](https://useharbinger.com), which shows coming soon until
  launch, and on staging at [useharbinger.dev](https://useharbinger.dev) until then.
- The documentation site, at `docs.` on the same domains, the design system's gallery included.
- The API reference, on the documentation site.

Harbinger is open source, so this repository is where all three are built.

## How we check it

Every pull request runs these checks, and nothing is merged or deployed to staging or production until they pass.
They run against production builds of the product and the docs, with a real API and database behind them, so the
signed-in pages are checked too.

- **Every page is scanned** with [axe](https://github.com/dequelabs/axe-core), in light and dark, at a desktop width
  (1280 pixels) and a phone's (375). A serious or critical violation of axe's WCAG 2.2 A and AA rules, or of its best
  practices, fails the check. So does a page without exactly one main heading and one main landmark, a page whose
  headings skip a level, a page without its own title or a language, and a phone-sized page that scrolls sideways.
- **The keyboard** is tested along the paths someone takes without a mouse: the skip link, the site's header and
  account menu, search, signing in, dialogs (focus goes in, stays in, and comes back when they close) and a
  workspace's sidebar. Wherever focus lands, it has to be visible.
- **Color contrast** is checked from the design system's colors, in both themes: at least 4.5:1 for text, and 3:1 for
  the edges of controls and the focus ring.
- **The code** is linted for accessibility mistakes, such as an image without alt text or a field without a label.

Animations and transitions end at once when your system asks for reduced motion.

## What isn't checked

Automated checks catch a good share of problems, but not all of them. Today:

- We don't test with screen readers on a schedule, or with people who rely on assistive technology.
- The checks run in one browser engine, Chromium.
- Only serious and critical axe findings fail a change; moderate and minor ones don't.
- The keyboard tests cover the paths above, not every page.

## Known limitations

Each exception the checks allow is listed in [`web/a11y/allowlist.json`](web/a11y/allowlist.json), with what's wrong
and what would fix it. Today every one is on a page of the design system's gallery, in the documentation site, and
most are in components the product doesn't use yet. For example, the gallery's table can't be scrolled sideways by
keyboard on a phone-sized screen.

## Reporting a barrier

If something in Harbinger is hard or impossible for you to use, please tell us.

- **On GitHub:** [report an accessibility barrier](https://github.com/flagon-io/harbinger/issues/new?template=accessibility.yml),
  a short form that asks for what's below.
- **By email:** if you can't or would rather not use GitHub, write to <hey@useharbinger.com>.

It helps to know:

- the page's address, or where you were in the product or the docs;
- what you were trying to do, and what got in the way;
- what you use: your browser and device, and any assistive technology, such as a screen reader or magnifier, with its
  version if you know it.

A screenshot or a recording helps if you can share one, but it's never required. Don't include passwords or anything
private from your workspace.

## What happens next

We read every report and reply to say we've seen it. We treat a barrier like any other bug that stops someone using
Harbinger: we'll tell you whether we can reproduce it and what we plan to do. We're a small team, so we can't promise a
date for a fix, but we'll keep the issue, or your email thread, updated as it moves.

## Contributing

Changes to the product and the docs keep these checks passing. To run them yourself, with local Postgres up
(`make up`), run `make a11y`. [docs/engineering/accessibility.md](docs/engineering/accessibility.md) explains what each
check does, how to read a failure, and how to propose an exception when something can't be fixed yet.
