---
title: Brand decisions
description: Why the mark is Reaper beside the name, what was wrong with the integrated H, and the open typeface question.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-08
---

The public [Brand](../../web/docs/content/docs/brand/index.mdx) section says how to use the mark. This page is why it's
the mark it is, and what's still open.

## The mark: Reaper

The mark is **Reaper**: an H whose crossbar is a scythe blade, raised mid-swing. The blade leaves the left stem where an
H's crossbar sits, just below the middle, and sweeps up past the right stem to a sharp point level with the stems'
tops. It's a letter first, so it reads as the name: the two stems and the open bottom read first. The blade going
further than the letter's frame is the omen a harbinger brings.

An earlier drawing started the blade low on the left stem, and it read as a diagonal, a mirrored N, rather than an H
with its crossbar raised; keep the heel at the crossbar's height.

It stands beside the name as a **lockup**: the mark, then "Harbinger" set as a word. The mark is never part of the word,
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
other.

## Open: the display typeface

The display face, the one the name in the lockup is set in, is **provisional**. Today's choice is a sharp,
high-contrast serif, and it works, but it sits too close to the brand type other AI products use. We want Harbinger's
type to be recognizably its own.

The plan is to keep iterating and move to a distinct face. Until we do:

- the mark doesn't depend on the face, so nothing about Reaper changes when it does;
- the name in the lockup is always set by the design system's `Wordmark`, never by hand, in the face the
  `--font-wordmark` token names, so changing the token changes it everywhere at once (the mark is sized from the
  face's cap height and follows); the files in `brand/` and the emails' logo are outlined from it and are redrawn with
  it;
- text and interface faces stay as they are; the question is only the display face.

What would settle it: a face that holds up in the lockup beside the blade, at a browser tab's size and a billboard's,
that's licensed for us to embed and ship, and that nobody would mistake for another product's.
