---
title: Brand decisions
description: Why the mark is Reaper beside the name, why the brand is Flare with Acid, and what was ruled out.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-08
---

The public [Brand](../../web/docs/content/docs/brand/index.mdx) section says how to use the mark, the colors and the
type. This page is why they're what they are.

## The mark: Reaper

The mark is **Reaper**: an H whose crossbar is a scythe blade, raised mid-swing. The blade leaves the left stem where an
H's crossbar sits, just below the middle, and sweeps up past the right stem to a sharp point level with the stems'
tops. It's a letter first, so it reads as the name: the two stems and the open bottom read first. The blade going
further than the letter's frame is the omen a harbinger brings.

An earlier drawing started the blade low on the left stem, and it read as a diagonal, a mirrored N, rather than an H
with its crossbar raised; keep the heel at the crossbar's height.

It stands beside the name as a **lockup**: the mark, then "HARBINGER" set as a word. The mark is never part of the word,
and never stands in for its H.

## What we dropped

The first version integrated the mark into the word: Reaper was the H of "Harbinger", with the blade reaching over the
letters that followed. It didn't work:

- **The blade collided with the "a".** To read as a scythe, the blade has to reach well past the stem; in the word,
  that reach ran into the next letter.
- **It read crudely.** With the blade fighting the letters beside it, the word looked like a logo forced into a word,
  not a name.
- **It tied the mark to one typeface.** The H was drawn in the wordmark face's units to sit among its letters, so
  changing the face meant redrawing the mark.

Set apart, the mark can be as bold as it needs to be, the name reads as a name, and either can change without the
other. That's what let the face change, below, without touching the mark.

## The system: Flare with Acid

Three directions were drawn in full, each with its color, type, site and MCP page: a cold, precise one; an ink and
paper one; and **Flare**, bold signal color. Flare won: void and bone, one signal color used in big flat fields, the
blade let loose as a streak across the page, and loud condensed capitals for the one line that matters. It says
Harbinger is sure of itself and easy to spot: said loudly once, then left to do the work. The omen is a flare, a sign
sent up so nobody misses it.

### Why Acid

Flare was first drawn in red. Six other signals were tried in its place, each checked in both themes, as a band, on
buttons and on the MCP page, and **Acid**, a hi-vis chartreuse (`#c6ff3d`, its deep shade `#4e7300` on light grounds),
was picked:

- **It's a literal signal.** It's the color of a safety vest and a warning light, made to be seen first, which is what
  a harbinger is.
- **It's ours.** It's already the color of its founder's own work, and of nobody else's in this field, so the brand
  starts from something true rather than a trend.
- **Nobody near us wears it.** Almost no AI or developer brand uses it: blue is software's default and violet is what
  AI products already wear, so either would blend in.
- **It works hardest where it's loudest.** A full band is the most legible of the six, void text on it at 16.7:1; on
  void it glows, and beside bone it stays fresh.
- **It leaves danger free.** A plain red can mean danger without ever looking like the brand.

Its cost is the light theme: the deep shade is quieter on bone, so light pages lean on the band, which stays Acid with
void text in both themes.

### Why not red or orange

- **Red** was Flare's first signal, and it's the color of danger. A brand in red makes every error look like the brand
  and the brand look like an error, and it sits too close to products that already own red.
- **Orange**, the ember the brand had before, is warm but common: it's the accent of a crowd of developer and AI tools,
  so it doesn't mark Harbinger out, and it too sits near danger and warnings.

The rest of the six were ruled out too: cobalt (blue, the most common brand color in software), ultraviolet (what AI
products wear), phosphor (reads as a terminal, and collides with green for success), glacier (cold, and close to many
developer tools). Fuchsia was the alternate, bolder and warmer, but it sits nearest red of the six.

### Type

- **Big Shoulders**, in capitals, for display: a condensed face drawn from street signage, tall and legible far away,
  so a headline reads as a sign, not a sentence. It replaces the provisional serif, which sat too close to the type
  other AI products use. It's loud, so it's kept to the marketing site, the wordmark and the MCP page's headline.
- **Schibsted Grotesk** for text and the interface: a newspaper's grotesk, sturdy and slightly warm. Reading surfaces,
  the docs and the app, title in it at a strong weight, so they stay calm.
- **Azeret Mono** for code and IDs: wide and even, with the display face's square shoulders.

All three are under the SIL Open Font License, loaded by the design system's `lib/fonts`. The wordmark is set by
`Wordmark`, never by hand, in the face the `--font-wordmark` token names; the mark is sized from the face's cap height,
so it follows any change on its own, and the files in `brand/` and the emails' logo are outlined from the face.

### The rules it keeps

- Every pairing passes WCAG AA, computed from the tokens in tests: 4.5:1 for text, 3:1 for a control's edge, the focus
  ring and a chart's marks.
- The mark is green in every header and lockup the interface sets, the name in the text's color, so the lockup reads
  with one green inflection: Acid on void, its deep shade on bone, where Acid itself is about 1.2:1. The mark is a
  graphic, so 3:1 on every surface is its bar, and the deep shade clears it at 4.9:1 on bone.
- One band of Acid a page, at most.
- The agents' color, ice, marks anything an agent did; success is verd.
- Danger always comes with a warning icon and a word, never as a band, and is kept far from the signal's hue.
