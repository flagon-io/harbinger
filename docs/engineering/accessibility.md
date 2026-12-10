---
title: Accessibility checks
description: What checks each page's accessibility, how to run the checks locally, and how to allow a known exception.
kind: how-to
owner: "@syntaqx"
reviewed: 2026-12-09
---

Accessibility is checked twice on every pull request: in the code, by lint, and in the browser, by the Accessibility
job, which is `make a11y`. What we promise the people who use Harbinger, and how they report a barrier, is in
[ACCESSIBILITY.md](../../ACCESSIBILITY.md): keep it true to what these checks do.

## In the code

`make lint` runs [jsx-a11y](https://github.com/jsx-eslint/eslint-plugin-jsx-a11y)'s strict rules over both apps and the
design system's own components, as errors ([`web/config/eslint.a11y.mjs`](../../web/config/eslint.a11y.mjs)). It
catches what the JSX shows on its own: an image without alt text, a field without a label, a role on the wrong element,
an `autoFocus` on a page that has just loaded. shadcn's files aren't linted, so they're never edited for it.

## In the browser

[`web/a11y`](../../web/a11y) runs in Chromium, with Playwright, against the web apps' production builds, served by
`next start` with their real Content-Security-Policy, and the API on the test database, migrated and seeded. All run
as `APP_ENV=test`, on their own ports (the API on 18780, www on 13780, the app on 13783, the docs on 13781), so `make dev` can run beside
them. The seeded workspace owner signs in once, through the sign-in form, and invites the seeded account new to
Harbinger, who signs in too, as does the seeded owner of the developer's workspace, for its seeded app's page; the
signed-in pages reuse their sessions. Inviting tries to send an email, so the API runs
with `HTTPS_PROXY` on a closed port: nothing leaves the machine. Go's toolchain, which builds it, stays online, to fetch
any module its cache lacks ([`lib/api.ts`](../../web/a11y/lib/api.ts)). In CI, a server that fails to start says why in
the log: the list reporter prints what the servers write to stderr.

- **The scan** visits every page in [`lib/pages.ts`](../../web/a11y/lib/pages.ts): every www and app route, an invitation's
  page as each of the people who might open it, the docs' home, the API reference, and every page the docs serve, the
  design system's gallery and the team's docs included. Search and a settings dialog are also scanned open. Each is
  seen light and dark, at 1280 and 375 pixels wide. It fails on a serious or critical violation of axe's WCAG 2.2 A and
  AA rules and its best practices, and on the page's structure: exactly one h1, headings that never skip a level, one
  main landmark, a `<title>` no other page has, `lang` on `<html>`, and nothing that scrolls sideways at 375.
- **The keyboard** checks the paths someone takes without a mouse: the skip link, the site's header, the app's account menu (one, at the header's end, on every signed-in page), a docs page's actions and its credits' tooltip, search, the app's command palette (a combobox over a listbox, through to Ask AI), signing in, dialogs (focus
  goes in, stays in, and comes back to what opened it on Escape) and a workspace's sidebar, collapsed and expanded.
  Wherever focus lands, it has to show: each element focus leaves must have looked different while it had it.

Which pages there are comes from the apps themselves: www's, the app's and the docs' routes from their `app/` folders, the docs'
pages from their `meta.json` files and the repository's `docs/` folder. Each route has its say in `lib/pages.ts`, a
visit or a reason it has none, and `make test-web` fails while one hasn't, so a new page is scanned from the start.

## Running it

With local Postgres up (`make up`):

```sh
make a11y
```

It builds the web apps, installs Chromium if it's missing, and runs everything, starting the API, www, the app and the docs and
stopping them at the end. The API gets a database of its own, `harbinger_a11y_<API port>`, dropped and made again,
empty, as each run starts: nothing `make test` or an earlier run did (seeding, which signs the seeded accounts out;
limits spent; tokens and invitations left behind) reaches it. Its servers are never shared: while another run holds
the ports, a run stops at once, saying so. Set `A11Y_API_PORT`, `A11Y_WWW_PORT`, `A11Y_APP_PORT` and `A11Y_DOCS_PORT` to run two at
once, each on its own ports and so its own database. The database's server is the test database's
(`HARBINGER_TEST_DATABASE_URL`, `HARBINGER_TEST_DATABASE_OWNER_URL` and, to make databases,
`HARBINGER_TEST_DATABASE_SUPERUSER_URL`).

Once the apps are built, the checks run on their own, faster, from `web/a11y`:

```sh
pnpm exec playwright test                                        # everything
pnpm exec playwright test --project=scan -g "app /settings"       # the pages whose name matches
pnpm exec playwright test --project=keyboard
```

A failing page lists each violation, with the element and where it was seen (`375px dark`). Its axe results are in
`test-results/<page>/axe.json`, and `pnpm exec playwright show-report` opens the whole run. In CI, a failed run uploads
both as the `accessibility-report` artifact.

## Allowing an exception

Fix what's found where it's ours. In shadcn's files, which are never edited, a look is a token or a rule in
`globals.css` and a behavior is a component of ours that wraps theirs (`web/ui/README.md`). What can't be fixed now
goes in [`web/a11y/allowlist.json`](../../web/a11y/allowlist.json), reviewed like any change:

```json
{
  "page": "docs /design-system/components/table",
  "rule": "scrollable-region-focusable",
  "reason": "What's wrong, why it isn't fixed now, and what would fix it."
}
```

- **`page`** is the page's name as a failure gives it: its app and route (`app /settings/tokens/[tokenId]`), and its
  state if it has several (`app /oauth/authorize (unknown app)`).
- **`rule`** is axe's rule ID or a structure check's: `one-h1`, `heading-order`, `one-main`, `title`, `lang`,
  `no-overflow`, or `unique-title`.
- **`reason`** says why, for whoever reviews it.

An entry covers one rule on one page, never a rule everywhere or a page wholesale, and an entry missing any of the
three is refused. An entry that no longer matches anything on its page fails that page, so a fixed exception comes out
in the change that fixes it.
