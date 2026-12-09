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
 * Reaper: an H whose crossbar is a scythe blade, reaching past the right stem. Drawn in Cormorant Garamond's units
 * (a 625 cap height), so it stands in for the face's H: x from 0, the baseline at y = height, the right stem's top 28
 * over the cap height. Two stems with chiselled tops, then the blade.
 */
export const mark = {
  width: 728,
  height: 653,
  /** the cap height, in the same units */
  cap: 625,
  d: "M0 653V56L112 0V653ZM436 653V56L548 0V653ZM56 251C260 183 566 79 728 177C600 201 330 361 56 357Z",
} as const;

/** The mark hinted to a 16-pixel grid, for favicons and anything under 24 pixels: whole-pixel stems, a heavier blade. */
export const markSmall = {
  size: 16,
  d: "M1 15V3L4 2V15ZM9 15V3L12 2V15ZM2.5 6.8C6 6 9.6 3.2 15.8 5.3C12.2 5.4 7 8.6 2.5 9.9Z",
} as const;

/** The app icon's geometry on a square of side size: the mark 60% wide, nudged right of center to balance the blade. */
export function iconLayout(size: number, inset = 0.2) {
  const scale = (size * (1 - 2 * inset)) / mark.width;
  return {
    scale,
    x: (size - mark.width * scale) / 2 + size * 0.012,
    y: (size - mark.height * scale) / 2,
    radius: size * 0.225,
  };
}
