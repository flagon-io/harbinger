# @harbinger/ui

Harbinger's design system: every [shadcn/ui](https://ui.shadcn.com) component, on Base UI, added with its CLI ahead of
need and drawn as shadcn draws it (its neutral palette, with the brand's green as the primary color), and ours beside
them (`LogoMark`, `Wordmark`, `ProductLockup`, the brand graphics (`Module`, `ModuleCorners`, `Signal`, `Scythe`),
`ThemeProvider`, `CSPProvider`, `InputOTP`, `ChartContainer`, `ThemeToggle`, the search dialog (`search-dialog`,
`search-command`), the consent manager (`ConsentProvider`, `ConsentBanner`, `ConsentGate`, `lib/consent`),
`HeaderActions`, `CompactFooter`, `NavigationProgress`, `SocialIcon`, `PageHeader`, `SettingsSection`, `SettingsList`,
`ListRow`, `Pager`, `StatusBadge`, `ComingSoon`, `NotFound`, `ErrorState`, `FormField`, `lib/tap`, `lib/fonts`,
`lib/brand`, `lib/icons`, `lib/social-icons`, `lib/og-image`). The web apps import from it; none styles its own
button.

| Path                     | What                                                                                                                                   |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------- |
| `src/styles/globals.css` | The structure: shadcn's token names and ours, Tailwind's mapping, the layout's measures, our rules                                     |
| `src/themes/<brand>.css` | A brand: every token's value, light and dark, and its faces, under `data-brand`                                                        |
| `src/components/ui/`     | shadcn's, as its CLI writes them: `@harbinger/ui/components/ui/<name>`                                                                 |
| `src/components/`        | Ours: `@harbinger/ui/components/<name>`                                                                                                |
| `src/lib/`               | shadcn's `utils` (`cn`) and `highlighter`; our `fonts`, `brands` (which one), `brand` (the mark), `tap`, `icons`, `og-image`           |
| `src/fonts/`             | The faces the link cards are drawn in, as files, with their licenses                                                                   |
| `scripts/icons.ts`       | Draws every icon file from the mark, and the emails' wordmark from the lockup (`make icons`); `make generate-check` keeps them current |
| `components.json`        | shadcn's CLI settings, so `add` writes here with our import paths                                                                      |

The baselines, what's here and how to add a component are in the docs' Design system section (`/design-system`,
outside production).

## Brands

A brand is a theme over shadcn's: one file in `src/themes/`, setting every token `globals.css` reads, for light and
dark, under `[data-brand="<name>"]`. A brand chooses colors and faces, never shapes: Flare, the one that ships, is
shadcn's neutral palette and corners with the brand's green as the primary color, Schibsted Grotesk for text, Azeret
Mono for code, and Big Shoulders for the wordmark alone. Both web apps put the brand on `<html>` from the server (`chosenBrand` in
`lib/brands`): `defaultBrand`, or, with `APP_ENV=local` only, the one the `harbinger-brand` cookie names, so a new
brand can be previewed beside the one that ships without touching it. To add one, copy `themes/flare.css`, rescope it,
import it in `globals.css`, and add its name to `lib/brands`, its faces to `lib/fonts` and its outside-the-CSS colors to
`lib/brand`. `themes.test.ts` fails if it misses a token in either theme; `globals.test.ts` checks its contrast. The
mark and lockups are shared: a brand colors them, never redraws them. The docs' baselines page says more.

## shadcn's files stay shadcn's

shadcn's files are never edited: `src/components/ui/`, `src/hooks/`, `lib/utils` and `lib/highlighter` stay exactly as
its CLI writes them, so updating is `shadcn add --all --overwrite` and nothing of ours is lost or argued over again.
Prettier and our lint skip them. What we want different goes on top, never inside:

- **A color or a face**: a token in the brand's file (every component reads only variables).
- **A fix**: a rule in `globals.css`, for what shadcn leaves broken, never for a look we'd prefer. Plain CSS outside
  any layer outranks Tailwind's utilities, which is how every clickable thing gets the pointer cursor shadcn leaves
  off.
- **A behavior or a default**: a component of ours in `src/components/` that wraps shadcn's.
- **A component shadcn has none of**: ours, in `src/components/`, in the same style.

Anything that corrects or replaces shadcn's is an override: it carries `shadcn override: <id>` where it lives, and an
entry in `src/shadcn-overrides.test.ts` naming the pattern in shadcn's file that made it necessary. When an update
changes that pattern, the test fails and names the override, so we can drop ours once shadcn does it itself
([docs/design/shadcn.md](../../docs/design/shadcn.md)).

## On every page

A signed-in page starts with `PageHeader`; a settings page is `SettingsSection`s holding a `SettingsList` of
`ListRow`s (with a `Pager` under a long one) or a `FactList`; a state is a `StatusBadge` in one of four tones (live,
settled, pending, failed). A title is `font-semibold tracking-tight`; a page's call to action is `Button` at
`size="lg"`. Any control a finger presses is 44 pixels below md: add `tapHeight` or `tapSize` from `lib/tap`.

## Adding or updating

```sh
cd web/ui && pnpm exec shadcn add <component>              # one more
cd web/ui && pnpm exec shadcn add --all --overwrite --yes  # every one, to shadcn's latest
```

A new component, shadcn's or ours, gets its page in the docs' component gallery in the same change; the docs' tests
fail without one (`/design-system/components` says how).

shadcn's CLI is a pinned dependency, so its version moves with Dependabot like any other. Overwriting rewrites only
shadcn's files: check that `package.json` and `globals.css` (ours) come out unchanged, and keep our versions if the CLI
pins an older one.
