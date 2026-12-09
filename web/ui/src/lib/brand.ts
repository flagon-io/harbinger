// Harbinger's mark and the page's colors, for what's drawn outside a page's CSS: the icons, the manifest and the
// browser's own chrome (theme-color). The colors are the background and foreground tokens in globals.css, as hex;
// globals.test.ts checks they still match.

/** The page's background in each theme: --background, light and dark. */
export const pageColors = { light: "#ffffff", dark: "#0a0a0a" } as const;

/** The mark's: its tile is --foreground and its letter --background, so it inverts with the theme as LogoMark does. */
export const markColors = {
  light: { tile: "#0a0a0a", letter: "#ffffff" },
  dark: { tile: "#fafafa", letter: "#0a0a0a" },
};

/**
 * The mark, until it has a drawn one: the initial on a rounded tile, as LogoMark shows it, here drawn as shapes, so it
 * looks the same at any size and needs no font. A 32 by 32 box: the tile, then the H's two stems and its bar.
 */
export const mark = {
  viewBox: "0 0 32 32",
  tile: { width: 32, height: 32, rx: 9 },
  letter: "M9 8h3.5v6.5h7V8H23v16h-3.5v-6.5h-7V24H9z",
};
