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
 * Reaper, raised: an H whose crossbar is a scythe blade mid-swing. Two stems, their tops sloping up to the right, then
 * the blade, one arc from the left stem where an H's crossbar sits, its underside just below the middle, up past the
 * right stem to a sharp point level with the stems' tops, leaving the H's open bottom clear under it on both sides.
 * Drawn in its own box, tight to the shape: x from 0 to the blade's point, the baseline at y = height.
 */
export const mark = {
  width: 90,
  height: 82,
  d: "M0 6L18 0V82H0ZM52 6L70 0V82H52ZM18 32C41.4 20.6 69.3 9.5 90 2C77.8 18.8 36.7 36.9 18 46Z",
  /** where the eye puts its middle: the area's center, x 36.4 of 90, as the stems outweigh the blade's reach */
  centroid: { x: 36.4, y: 39.8 },
} as const;

/**
 * The module: a square whose side is the mark's stem, 18 of its 82 units, the brand's measure for what's drawn around
 * the mark on the marketing site and in print (the hero's corners, the signal; components/brand-graphics). Never in the
 * signed-in app, which stays plain.
 */
export const brandModule = { side: 18, of: mark.height } as const;

/**
 * The mark hinted to a 16-pixel grid, for favicons and anything under 24 pixels: stems three whole pixels wide, a gap
 * of five, and the blade thickened past the right stem so its point still shows.
 */
export const markSmall = {
  size: 16,
  d: "M1 15V4L4 3V15ZM9 15V4L12 3V15ZM4 7C7.4 5.4 11.6 3.7 15.2 2.6C13.9 4.6 11.6 5.9 9.5 6.9C7.6 7.8 5.7 8.6 4 9.6Z",
} as const;

/**
 * The favicon hinted to a 16-pixel grid (icons.ts, favicon): the tile, its corners radius, and the mark on it as large
 * as the tile allows, so it still reads in a tab: stems three whole pixels wide with a gap of four, two pixels in from
 * the left and the bottom, and the blade thickened past the right stem so its point still shows. Doubled, it's the
 * 32-pixel icon, its stems six pixels wide.
 */
export const iconSmall = {
  size: 16,
  radius: 3.4,
  d: "M2 14V3.8L5 3V14ZM9 14V3.8L12 3V14ZM5 7.3C7.6 6 11.3 4.4 14.6 3.3C13.6 5 11.8 6.3 10 7.2C8.4 8 6.6 8.7 5 9.6Z",
} as const;

/**
 * The lockup: the mark beside the name, "HARBINGER" in Big Shoulders ExtraBold capitals, on one baseline. Measured in
 * the face's own cap height (0.8 of its em): the mark is markHeight cap heights tall, so its stems' low corners stand
 * just under the cap height and their sloped peaks a little over it, the overshoot a slanted top needs to look level
 * with flat capitals; then a gap of gap times the mark's width before the word.
 */
export const lockup = { markHeight: 1.06, gap: 0.28 } as const;

/**
 * A product's lockup (ProductLockup): the mark as tall as in the lockup, a slash, then the product's name. Set by eye
 * and measured, so the slash sits in the optical middle of the line:
 *
 * - space: the room either side of the slash, in mark widths. The slash's own sidebearings add a little more, so the
 *   three still read as one name.
 * - nudge: the slash moved toward the mark, in mark widths, as the blade's point reaches past the right stem over only
 *   the top of the mark: measured across the line's height, the gaps either side of the slash then come out even.
 * - lift: the slash raised, in cap heights, since the face's slash drops below the baseline further than it rises
 *   over the mark: raised, it overshoots the mark's top and its feet by the same.
 */
export const productLockup = { space: 0.12, nudge: 0.065, lift: 0.155 } as const;

/**
 * What the lead lockup needs of the wordmark's face, Big Shoulders ExtraBold, in its cap heights (1600 of its 2000-unit
 * em), measured from its outlines: the H's advance (1015); the A's left side bearing at its foot (38); and its
 * shoulder, how far in from its foot its left edge is at the cap height (214), the slope the blade must clear. A new
 * wordmark face means measuring these again.
 */
export const wordmarkFace = { hAdvance: 1015 / 1600, aBearing: 38 / 1600, aShoulder: 214 / 1600 } as const;

/**
 * The lead lockup, for display sizes only (Wordmark's lead): the mark as drawn, standing in for the name's H as a lead
 * letter, then "ARBINGER". Measured in the face's cap heights:
 *
 * - markHeight: the mark's peak, 1.3 cap heights. At that height the blade's underside leaves the right stem at the cap
 *   height itself and only rises from there, so the A sits under the blade, never against it.
 * - space: from the right stem's outer edge to the A's foot, the face's own space between an H and an A (190 units,
 *   with the wordmark's tracking), so the word keeps its rhythm.
 */
export const leadLockup = { markHeight: 1.3, space: 190 / 1600 } as const;

/** The right stem's outer edge, in the mark's units: past it, only the blade. */
export const markStemRight = 70;

/**
 * The lead lockup's layout, in cap heights from the mark's left edge: the mark's width; its right stem's outer edge;
 * where the A's advance starts (its foot space past the stem, less its side bearing); and the margin after the hidden
 * H's own advance that puts it there (less the tracking, which CSS adds after the H too, in ems).
 */
export function leadLayout() {
  const scale = leadLockup.markHeight / mark.height;
  const stemRight = markStemRight * scale;
  const aOrigin = stemRight + leadLockup.space - wordmarkFace.aBearing;
  return { markWidth: mark.width * scale, stemRight, aOrigin, hMargin: aOrigin - wordmarkFace.hAdvance };
}

/**
 * The app icon's geometry on a square of side size: the mark 60% of the tile wide (less inset on both sides), and
 * centered optically, halfway between its box's middle and its area's, so the stems sit in the middle and the
 * blade's point reaches out of it.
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
