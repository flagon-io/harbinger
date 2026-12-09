// Harbinger's brand, drawn as data: the mark, the palette, and the page's colors, for what's drawn outside a page's CSS
// (the icons, the manifest, the browser's own chrome) and for LogoMark and Wordmark. The mark and its lockups are
// documented in the docs' Brand section; brand/ at the repository's root has them as files.

/** The page's background in each theme: --background, light and dark (globals.test.ts checks they still match). */
export const pageColors = { light: "#ffffff", dark: "#0a0a0a" } as const;

/** The brand's palette: void, bone and blood red, and the neutrals between them. The mark is only ever one of these. */
export const palette = {
  void: "#0b0a0c",
  char: "#171518",
  smoke: "#3a363b",
  ash: "#a39b91",
  parchment: "#d9d2c6",
  bone: "#ece6da",
  blood: "#c42b1f",
} as const;

/** The app icon's: a void tile and a bone mark, whatever the theme, since a home screen puts its own ground behind it. */
export const markColors = { tile: palette.void, mark: palette.bone } as const;

/**
 * Reaper, raised: an H whose crossbar is a scythe blade mid-swing. Two stems, their tops sloping up to the right, then
 * the blade, one arc from low on the left stem up past the right one to a sharp point level with the stems' tops.
 * Drawn in its own box, tight to the shape: x from 0 to the blade's point, the baseline at y = height.
 */
export const mark = {
  width: 90,
  height: 82,
  d: "M0 6L18 0V82H0ZM52 6L70 0V82H52ZM18 48C38.5 32 66 11.7 90 2C76.2 24 38.5 46 18 62Z",
  /** where the eye puts its middle: the area's center, x 36.8 of 90, as the stems outweigh the blade's reach */
  centroid: { x: 36.8, y: 41.2 },
} as const;

/**
 * The mark hinted to a 16-pixel grid, for favicons and anything under 24 pixels: stems three whole pixels wide, a gap
 * of five, and the blade thickened past the right stem so its point still shows.
 */
export const markSmall = {
  size: 16,
  d: "M1 15V4L4 3V15ZM9 15V4L12 3V15ZM4 9.5C7 7.2 10.8 4.6 15.2 2.6C14.2 4.6 12.8 5.9 11 7.3C8.6 9.1 6 10.4 4 12Z",
} as const;

/**
 * The lockup: the mark beside the name, on one baseline. The mark is markHeight cap heights tall, so its left stem's
 * top stands just over the cap height and the sloped peak a little higher, the overshoot a slanted top needs to look
 * level with the letters; then a gap of gap times the mark's width before the word.
 */
export const lockup = { markHeight: 1.12, gap: 0.3 } as const;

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
