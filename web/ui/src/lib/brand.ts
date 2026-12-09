import { defaultBrand, type Brand } from "@harbinger/ui/lib/brands";

// Harbinger's brand, drawn as data: the mark, the palette, and the page's colors, for what's drawn outside a page's CSS
// (the icons, the manifest, the browser's own chrome) and for LogoMark and Wordmark. The mark and its lockups are
// documented in the docs' Brand section; brand/ at the repository's root has them as files.
//
// The colors are each brand's (brandColors), and what's exported is the default brand's, since the icons and the
// manifest are built once for every visitor. The mark and its lockups are shared by every brand: they're Harbinger's
// name, a trademark, the same shape in the files, the emails and the icons, so a brand colors and sets them, never
// redraws them.

const flarePalette = {
  void: "#0b0a0c",
  char: "#171518",
  smoke: "#3a363b",
  ash: "#a39b91",
  parchment: "#d9d2c6",
  bone: "#ece6da",
  acid: "#c6ff3d",
  acidDeep: "#4e7300",
  ice: "#a9d3f0",
  verd: "#7fd7a0",
} as const;

/** Each brand's colors drawn outside the CSS. */
export const brandColors = {
  flare: {
    /**
     * Flare with Acid: void, bone and Acid, the signal, and the neutrals between them; Acid's deep shade for text on a
     * light ground; Ice, the agents' color, and Verd, success. The mark is only ever void, bone or Acid.
     */
    palette: flarePalette,
    /** The page's background in each theme: --background, light and dark (globals.test.ts checks they match). */
    pageColors: { light: "#f4f0e8", dark: "#0b0a0c" },
    /** The app icon's: a void tile and an acid mark, whatever the theme, since a home screen puts its own ground behind it. */
    markColors: { tile: flarePalette.void, mark: flarePalette.acid },
  },
} as const satisfies Record<Brand, unknown>;

/** The default brand's palette, page colors and app icon colors. */
export const { palette, pageColors, markColors } = brandColors[defaultBrand];

/**
 * Reaper: an H whose crossbar is a scythe blade. Two stems, their tops sloping up to the right, then the blade, a
 * crescent: its heel leaves the left stem 24 units deep, where an H's crossbar sits; its back is convex and its edge
 * concave, and it sweeps up past the right stem to its crest, then hooks down to a needle tip at the box's right edge,
 * leaving the H's open bottom clear under it on both sides. One triangular nick bites into the edge between the stems.
 * Drawn in its own box, tight to the shape: x from 0 to the tip, the baseline at y = height.
 */
export const mark = {
  width: 108,
  height: 82,
  d: "M0 6L18 0V82H0ZM52 6L70 0V82H52ZM18 27.5C34 19.5 62 10 84 8C96 7 104 14 108 28C100 20 92 18 84 19C70.4 20.2 54.5 27.2 40.5 35.6L34.6 30.4L31.5 41.3C26.5 44.7 21.9 48.2 18 51.5Z",
  /** where the eye puts its middle: the area's center, x 39.8 of 108, as the stems outweigh the blade's reach */
  centroid: { x: 39.8, y: 37.9 },
  /** the blade's tip, the needle its hook ends in: the mark's right edge, below the blade's crest */
  tip: { x: 108, y: 28 },
} as const;

/**
 * The module: a square whose side is the mark's stem, 18 of its 82 units, the brand's measure for what's drawn around
 * the mark on the marketing site and in print (the hero's corners, the signal; components/brand-graphics). Never in the
 * signed-in app, which stays plain.
 */
export const brandModule = { side: 18, of: mark.height } as const;

/**
 * The mark hinted to a 16-pixel grid, for favicons and anything under 24 pixels: stems three whole pixels wide, a gap
 * of five, the heel 5.6 pixels deep, and the hook thickened past the right stem so its tip still shows. The nick is
 * left out: below 32 pixels it's a smudge, not a bite.
 */
export const markSmall = {
  size: 16,
  d: "M1 15V4L4 3V15ZM9 15V4L12 3V15ZM4 5.6C6.8 4.2 10 3.2 12.6 2.8C14.6 2.5 15.8 4 15.8 7.2C15.2 6 14.4 5.2 13.2 5.2C10.4 5.3 6.4 8.4 4 11.2Z",
} as const;

/**
 * The favicon hinted to a 16-pixel grid (icons.ts, favicon): the tile, its corners radius, and the mark on it as large
 * as the tile allows, so it still reads in a tab: stems three whole pixels wide with a gap of four, two pixels in from
 * the left and the bottom, and markSmall's blade fitted between them, its hook's tip a pixel in from the tile's edge,
 * with no nick. Doubled, it's the 32-pixel icon, its stems six pixels wide.
 */
export const iconSmall = {
  size: 16,
  radius: 3.4,
  d: "M2 14V3.8L5 3V14ZM9 14V3.8L12 3V14ZM5 5.4C7.4 4.1 10.2 3.2 12.5 2.8C14 2.5 14.9 3.9 14.9 6.8C14.4 5.8 13.8 5 12.9 5C10.6 5.1 7.1 8 5 10.5Z",
} as const;

/**
 * The lockup: the mark beside the name, "HARBINGER" in Big Shoulders ExtraBold capitals, on one baseline. Measured in
 * the face's own cap height (0.8 of its em): the mark is markHeight cap heights tall, so its stems' low corners stand
 * just under the cap height and their sloped peaks a little over it, the overshoot a slanted top needs to look level
 * with flat capitals; then a gap of gap times the mark's width before the word.
 */
export const lockup = { markHeight: 1.06, gap: 0.21 } as const;

/**
 * A product's lockup (ProductLockup): the mark as tall as in the lockup, a slash, then the product's name. Set by eye
 * and measured, so the slash sits in the optical middle of the line:
 *
 * - space: the room either side of the slash, in mark widths. The slash's own sidebearings add a little more, so the
 *   three still read as one name.
 * - nudge: the slash moved toward the mark, in mark widths, as the blade's hook reaches past the right stem over only
 *   the top of the mark: measured across the line's height, the gaps either side of the slash then come out even.
 * - lift: the slash raised, in cap heights, since the face's slash drops below the baseline further than it rises
 *   over the mark: raised, it overshoots the mark's top and its feet by the same.
 */
export const productLockup = { space: 0.1, nudge: 0.03, lift: 0.155 } as const;

/**
 * What the lead lockup needs of the wordmark's face, Big Shoulders ExtraBold, in its cap heights (1600 of its 2000-unit
 * em), measured from its outlines: the H's advance (1015); the A's left side bearing at its foot (38); and its
 * shoulder, how far in from its foot its left edge is at the cap height (214), the slope the blade's tip is measured
 * to. A new wordmark face means measuring these again.
 */
export const wordmarkFace = { hAdvance: 1015 / 1600, aBearing: 38 / 1600, aShoulder: 214 / 1600 } as const;

/**
 * The lead lockup, for display sizes only (Wordmark's lead): the mark as drawn, standing in for the name's H as a lead
 * letter, then "ARBINGER". Measured in the face's cap heights:
 *
 * - markHeight: the mark's peak, 1.3 cap heights, so the stems stand over the word as a lead letter.
 * - space: from the blade's tip to the A's left side, at the tip's height, the face's own space between an H and an A
 *   (190 units, with the wordmark's tracking), so the word keeps its rhythm. The hook overhangs the gap before the A
 *   and never reaches over it.
 */
export const leadLockup = { markHeight: 1.3, space: 190 / 1600 } as const;

/**
 * The lead lockup's layout, in cap heights from the mark's left edge: the mark's width; the blade's tip, across and up
 * from the baseline; the A's left side at the tip's height, measured from the A's advance (its side bearing at its
 * foot, plus its shoulder's slope that far up); where the A's advance starts, so that side is the space past the tip;
 * and the margin after the hidden H's own advance that puts it there (less the tracking, which CSS adds after the H
 * too, in ems).
 */
export function leadLayout() {
  const scale = leadLockup.markHeight / mark.height;
  const tip = { x: mark.tip.x * scale, height: (mark.height - mark.tip.y) * scale };
  const { aBearing, aShoulder, hAdvance } = wordmarkFace;
  const aEdge = aBearing + aShoulder * Math.min(tip.height, 1);
  const aOrigin = tip.x + leadLockup.space - aEdge;
  return { markWidth: mark.width * scale, tip, aEdge, aOrigin, hMargin: aOrigin - hAdvance };
}

/**
 * The app icon's geometry on a square of side size: the mark 60% of the tile wide (less inset on both sides), and
 * centered optically, halfway between its box's middle and its area's, so the stems sit in the middle and the
 * blade's hook reaches out of it.
 */
export function iconLayout(size: number, inset = 0.2) {
  const scale = (size * (1 - 2 * inset)) / mark.width;
  const optical = (mark.width / 2 - mark.centroid.x) / 2;
  return {
    scale,
    x: (size - mark.width * scale) / 2 + optical * scale,
    y: (size - mark.height * scale) / 2,
    radius: size * 0.225,
  };
}
