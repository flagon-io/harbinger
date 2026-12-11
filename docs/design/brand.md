---
title: Brand system
description: The mark, Reaper, and its lockups; the system, shadcn with Acid; the type; and the rules they keep.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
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

## The system: shadcn, with Acid

**Flare** is the brand's file in the design system (`web/ui/src/themes/flare.css`), and it's shadcn's own look:
shadcn's neutral palette, its corners (`--radius` of 0.625rem) and its components as its CLI draws them, with one
change of color. The brand's green, Acid, is the primary color: the main button, the current item, a chart's first
series, and the mark. Everything else is shadcn's, so a page reads as a well-made tool, and the green says whose.
The emails wear the same: Flare's neutrals and corners written out as hex, the header's lockup as their logo, and the
green for the button and links ([Emails](../../web/docs/content/docs/design-system/emails.mdx)).

### Acid

The green is **Acid**, a hi-vis chartreuse (`#c6ff3d`), with its deep shade (`#4e7300`) on light grounds:

- **It's a literal signal.** It's the color of a safety vest and a warning light, made to be seen first, which is what
  a harbinger is.
- **It's ours.** It's already the color of its founder's own work, and of nobody else's in this field, so the brand
  starts from something true rather than a trend.
- **Nobody near us wears it.** Blue is software's default and violet is what AI products wear; Acid stands apart from
  both.
- **It leaves danger free.** A plain red can mean danger without ever looking like the brand.

In light, the primary is the deep shade with white on it; in dark, Acid itself with near-black on it. Acid is about
1.2:1 on white, so it never sits on a light ground as itself.

### Type

- **Schibsted Grotesk** for text, the interface and every heading: a newspaper's grotesk, sturdy and slightly warm.
  Titles are set in it at a semibold weight, tightly tracked, as shadcn's blocks set them.
- **Azeret Mono** for code and IDs: wide and even.
- **Big Shoulders**, in capitals, for the wordmark alone: a condensed face drawn from street signage, so the name reads
  as a sign. It's never set as a headline or any other text.

All three are under the SIL Open Font License, loaded by the design system's `lib/fonts`. The wordmark is set by
`Wordmark`, never by hand, in the face the `--font-wordmark` token names; the mark is sized from the face's cap height,
so it follows any change on its own, and the files in `brand/` and the emails' logo are outlined from the face.

### The rules it keeps

- Every pairing passes WCAG AA, computed from the tokens in tests: 4.5:1 for text, 3:1 for a control's edge, the focus
  ring and a chart's marks.
- The mark is green in every header and lockup the interface sets, the name in the text's color, so the lockup reads
  with one green inflection: Acid on the dark ground, its deep shade on the light one. The mark is a graphic, so 3:1
  on every surface is its bar, and the deep shade clears it at about 5.6:1 on white.
- The agents' color, ice, marks anything an agent did, in the product and in the site's drawings of it; success is
  verd; warning, for what works but not well (a degraded status), is amber. A status is shown as a badge in one of
  four tones (`StatusBadge`: live, settled, pending, failed), always with its word, so the color is never the only
  signal.
- Danger always comes with a word, and a warning icon where it can't be undone, and is kept far from the green's hue.

## The module, the signal and the scythe

The pages about Harbinger may frame a hero with pieces measured from the mark, so the page around the mark shares its
weight ([The module and the signal](../../web/docs/content/docs/brand/module.mdx)):

- **The module** is a square as wide as the mark's stem, 18 of its 82 units (`brandModule`): the mark's own stroke.
- **The corners** are four modules inset from a hero's edges, and nothing between them.
- **The signal** is a module with four rings spreading and fading out from it: the flare going up, drawn as geometry.
- **The scythe** rises from the signal's module: the mark's blade given back its handle, so the omen is the whole
  tool, raised.

They're for marketing and print; the signed-in app stays plain. Each is flat, in `--mark`, drawn on the server as SVG,
decoration hidden from assistive technology.

### The scythe

It's built from the mark rather than drawn beside it, so it can only be ours:

- **The blade** is the mark's blade, the path itself (heel, crescent, nick and hook) cut where it leaves the left stem,
  at two and a quarter times the mark.
- **The snath** is one module thick: two thirds of the blade's stem at that size, as a handle is slighter than the
  blade's root. It rises up and to the right from the signal's module and bends a little toward the blade near its top,
  as a real snath does.
- **The elbow** makes it a scythe. A real blade is hafted at the snath's top and juts off at about a right angle, so
  the blade's heel lies along the snath a half module short of its end, and the blade leaves at 72 degrees: the mark's
  own angle between stem and blade, about 63, opened toward a scythe's.
- **The nibs**, its two grips, stand off the snath's back, half a module thick.

Its motion is CSS: as the page opens it swings up once about the module, from lying toward the right to just past its
rest; the blade catches the light as it lands, a strip of light run across it once; and as the page scrolls on it dips
a little, where the browser ties animation to scrolling. Each motion runs only when nobody asked for less: with reduced
motion it's drawn at rest, without the light.
