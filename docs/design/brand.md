---
title: Brand system
description: The mark, Reaper, and its lockups; the system, Flare with Acid; the type; and the rules they keep.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

The public [Brand](../../web/docs/content/docs/brand/index.mdx) section says how to use the mark, the colors and the
type. This page is why they're what they are.

## The mark: Reaper

The mark is **Reaper**: an H whose crossbar is a scythe blade. The blade is a crescent, with a convex back and a
concave edge. Its heel leaves the left stem 24 units deep, where an H's crossbar sits; it sweeps up past the right stem,
crests, and hooks down to a needle tip, with one triangular nick in its edge. It's a letter first, so it reads as the
name: the two stems and the open bottom read first. The blade going further than the letter's frame is the omen a
harbinger brings.

The heel is deep, so the blade reads as a heavy blade root that thins into the crescent and the hook, the shape of a
real scythe. The depth comes from both sides: the back starts higher and the edge drops lower at the stem, then curves
up fast, so the H's upper counter stays open and the crossbar still reads as one stroke. Deeper, and the crossbar turns
into a wedge and the letter leans toward an N. The hook gives the blade its end without a point at the corner of the
box: the tip hangs below the crest, so it never pokes past the stems' tops. Under 24 pixels the hinted drawing keeps
the heel and the hook and leaves the nick out, which that small is a smudge, not a bite.

It stands beside the name as a **lockup**: the mark, then "HARBINGER" set as a word. That's the name wherever it's
read at ordinary sizes: the headers, the footer, the sign-in pages, the emails, a product's lockup, and anything set
under 32 pixels. Set apart, the mark can be as bold as it needs to be, the name reads as a name, and either can change
without the other. The smaller footer (`CompactFooter`, at the foot of the docs and the last row of the marketing
site's footer) is signed with the mark alone, the name in its link's label: the lockup above has already said it.

The name is always written out in full, "HARBINGER", beside the mark, never with the mark standing in for its H. The
mark is already an H, but set in the word's place it turns the name into a puzzle: the eye reads "ARBINGER" and the
blade, at any size, and the name stops being the one word people say, search for and type. So the mark and the name
each keep their own job: the mark is the sign, the name is the word. The same lockup, in the same proportions, signs
the headers, the emails and the social cards; at display sizes it's simply set bigger.

## The system: Flare with Acid

**Flare** is bold signal color: void and bone, one signal color used in big flat fields, the blade let loose as a
streak across the page, and loud condensed capitals for the one line that matters. It says Harbinger is sure of itself
and easy to spot: said loudly once, then left to do the work. The omen is a flare, a sign sent up so nobody misses it.

### Acid

The signal is **Acid**, a hi-vis chartreuse (`#c6ff3d`, its deep shade `#4e7300` on light grounds):

- **It's a literal signal.** It's the color of a safety vest and a warning light, made to be seen first, which is what
  a harbinger is.
- **It's ours.** It's already the color of its founder's own work, and of nobody else's in this field, so the brand
  starts from something true rather than a trend.
- **Nobody near us wears it.** Blue is software's default and violet is what AI products wear; Acid stands apart from
  both.
- **It works hardest where it's loudest.** A full band is the most legible use of it, void text on it at 16.7:1; on
  void it glows, and beside bone it stays fresh.
- **It leaves danger free.** A plain red can mean danger without ever looking like the brand.

Its cost is the light theme: the deep shade is quieter on bone, so light pages lean on the band, which stays Acid with
void text in both themes.

### Type

- **Big Shoulders**, in capitals, for display: a condensed face drawn from street signage, tall and legible far away,
  so a headline reads as a sign, not a sentence. It's loud, so it's kept to the marketing site, the wordmark and the
  MCP page's headline.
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
- The agents' color, ice, marks anything an agent did; success is verd; warning, for what works but not well (a
  degraded status), is amber: a deep amber in light, deep enough to be text and to carry white as verd does, and a
  bright one in dark. A status is green, amber or red as a status page draws it, always beside its word, so the color
  is never the only signal.
- Danger always comes with a warning icon and a word, never as a band, and is kept far from the signal's hue.

## The module, the corners and the signal

The marketing site frames its hero with pieces measured from the mark, so the page around the mark shares its weight
([The module and the signal](../../web/docs/content/docs/brand/module.mdx)):

- **The module** is a square as wide as the mark's stem, 18 of its 82 units (`brandModule`): the frame repeats the
  mark's own stroke.
- **The corners** are four modules inset from the hero's edges, and nothing between them: the frame, with no
  information of its own.
- **The signal** is a module with four rings spreading and fading out from it, the streak sweeping up from its middle:
  the flare going up, drawn as geometry.

They're for marketing and print; the signed-in app stays plain. The module and the innermost ring take `--mark`, so
they meet a graphic's 3:1 on every surface (Acid's deep shade on bone); the outer rings fade from the quiet text's color
and are decoration, behind the content and hidden from assistive technology. One signal a page, and none where it would
crowd the headline.
