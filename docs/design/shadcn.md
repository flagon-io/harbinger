---
title: Building on shadcn
description: Why shadcn's components are never edited, how ours go on top of them, and how an update takes shadcn's latest without losing anything of ours.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Every component in Harbinger is shadcn's, and looks as shadcn draws it: its neutral palette, its corners, its type
scale and spacing. The brand changes one thing, the primary color, to its green ([Brand system](brand.md)). We want
shadcn's latest whenever it ships, in one command, without losing anything we've changed, and we want to stop changing
what shadcn has since fixed. Both halves are rules, and both are checked.

## shadcn's files stay as its CLI writes them

`web/ui/src/components/ui/`, shadcn's hooks and its lib files are never edited, not even for a one-line fix. Prettier
and our lint skip them. Everything we want different goes on top:

- **A color or a face**: a token, set by the brand's file (`web/ui/src/themes/flare.css`). Every component reads only
  variables, so the brand never touches a component at all. Shapes are shadcn's: no token of ours reshapes a button,
  a field or a badge.
- **A fix**: a rule in our CSS, outside any layer, which outranks Tailwind's utilities, for what shadcn leaves broken
  (an accessibility failure, a bug), never for a look we'd prefer. It matches shadcn's component by its `data-slot`, or
  by the class it's correcting.
- **A behavior or a default**: a component of ours in `web/ui/src/components/` that wraps shadcn's, and the apps'
  lint makes them import ours.
- **Something shadcn has none of**: a component of ours, in the same style.

So updating is one command, and nothing of ours is in the files it rewrites:

```sh
cd web/ui && pnpm exec shadcn add --all --overwrite --yes
```

## Every override says why, and knows when it's no longer needed

A token is the brand's to set. Anything else that corrects or replaces what shadcn does is an override: it exists
because of something in shadcn's files, and should go when that changes. Each one is:

- **Marked where it lives**, with `shadcn override: <id>`: in the comment over its CSS rules, or in the doc comment of
  the component that wraps shadcn's. The comment says what shadcn does and why we don't want it.
- **Listed with its canary** in `web/ui/src/shadcn-overrides.test.ts`: the pattern in shadcn's file that made it
  necessary, such as the cursor its buttons leave off or the style element its chart writes without a nonce.

The test fails when:

- **a canary's pattern changes**: shadcn has fixed it, or moved it. The failure names the override to look at.
- **a marker and an entry don't match**: an override with no canary, or a canary for an override that's gone.
- **a rule of ours matches a `data-slot`** without a marker over it.

## The fixes we keep

Each is in `web/ui/src/shadcn-overrides.test.ts` with its canary:

- **pointer-cursor**: whatever can be clicked shows the pointer.
- **checkbox-indeterminate**: a partly checked checkbox looks chosen and shows a dash.
- **trace-contrast**: a trace's description and a waiting step at full strength, so muted text keeps 4.5:1.
- **scroll-area-thumb**: a Scroll Area's thumb in the theme's colors, like every other scrollbar.
- **sidebar-resize**: a sidebar dragged to a new width follows the pointer at once.
- **sidebar-collapsed-label**: a collapsed sidebar's hidden group label no longer takes the pointer.
- **tile-colors**: a tile keeps its colors inside a highlighted menu row.
- **brand-syntax**: code is colored by the brand's tokens, each 4.5:1, as classes rather than inline colors.
- **input-otp-nonce** and **chart-style-nonce**: the style elements those components write carry the page's nonce.

Beside them, the stylesheet holds what isn't a fix to shadcn: reduced motion for everyone who asks for it, scrollbars
in the theme's colors, and the scythe's motion.

## What every page shares

A few parts of ours, each built from shadcn's, so pages don't each make their own:

- **`PageHeader`**: a signed-in page's title, its line, and its actions at the right, over a rule.
- **`SettingsSection`**, **`SettingsList`**, **`ListRow`**, **`Pager`** and **`FactList`**: a settings page's
  sections, its bordered lists of rows (shadcn's Item), the pager under them, and facts as a term and its value.
- **`StatusBadge`**: a state as shadcn's Badge in one of four tones (live, settled, pending, failed), so a page maps its
  states to tones, never to a badge's variant.
- **`NotFound`**, **`ErrorState`** and **`ComingSoon`**: on shadcn's Empty.
- **`lib/tap`**: `tapHeight` and `tapSize`, which make a control a finger's 44 pixels below md, where shadcn's are 32
  to 40; the accessibility suite checks every control on a phone.

Titles are the text's face at a semibold weight, tightly tracked (`font-semibold tracking-tight`); a page's call to
action is shadcn's `Button`, at `size="lg"` where it leads a page.

## Updating, step by step

1. Run the update. Check that `package.json` and our CSS come out unchanged, and keep our dependency versions if the
   CLI pins older ones.
2. Run `make test`. Each failing canary is a place shadcn changed under an override of ours.
3. For each one, read shadcn's new version:
   - **It now does what ours did**, or better: delete our override, its marker and its entry. The update is the fix.
   - **It moved what we correct**, under a new class or a new structure: update our rule and the canary's pattern.
   - **It changed in a way ours no longer suits**: rework ours, and say why in its comment.
4. Look at a page that uses each changed component in the gallery (`/design-system/components`), light and dark, then
   run `make a11y`.
5. Ship the update as its own change, with the overrides it removed named in the body, so the history says when we
   stopped needing each one.

A new override follows the same path from the start: the rule or wrapper, its marker, its entry with a canary, in the
same change. The component gallery and `web/ui/README.md` say how ours and shadcn's sit side by side.
