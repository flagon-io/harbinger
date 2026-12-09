// Harbinger's icons as SVG documents, drawn from the mark in brand.ts: the favicon, hinted to 16 pixels, and the app
// icon at any size. `make icons` (web/ui/scripts/icons.ts) writes every icon file the sites, the MCP page and brand/
// serve from these, rasterizing them where a PNG or an ICO is needed, and `make generate-check` fails when a file
// differs from what these draw.

import { iconLayout, iconSmall, mark, markColors } from "./brand.ts";

/**
 * The app icon's shapes:
 *
 * - rounded: the tile with its corners (the manifest's ordinary icons, brand/'s app icon).
 * - square: opaque to the edges, for iOS, which rounds the corners itself and fills transparent ones with black.
 * - maskable: opaque too, for platforms that crop the icon to their own shape, with the mark kept well inside the
 *   middle 80% the crop never reaches.
 */
export type IconShape = "rounded" | "square" | "maskable";

const svg = (size: number, body: string, title?: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size} ${size}"${title ? ` role="img" aria-label="${title}"><title>${title}</title>` : ">"}${body}</svg>\n`;

const round = (n: number) => Number(n.toFixed(3));

/** The app icon: the acid mark on a void tile, in every theme, since a home screen puts its own ground behind it. */
export function appIcon(size: number, shape: IconShape = "rounded", title?: string): string {
  const { scale, x, y, radius } = iconLayout(size, shape === "maskable" ? 0.27 : 0.2);
  const rx = shape === "rounded" ? ` rx="${round(radius)}"` : "";
  return svg(
    size,
    `<rect width="${size}" height="${size}"${rx} fill="${markColors.tile}"/>` +
      `<path transform="translate(${round(x)} ${round(y)}) scale(${round(scale)})" fill="${markColors.mark}" d="${mark.d}"/>`,
    title,
  );
}

/**
 * The favicon: the hinted mark on its tile, 16 pixels square. In a light theme, the acid mark on a void tile, as the
 * app icon; in a dark one the two change places, an acid tile with the mark cut in void, so the tile keeps its edge on
 * a dark tab bar instead of sinking into it. Given a scheme, it's that one alone, with no style to follow the system's
 * (for favicon.ico, which can't).
 */
export function favicon(scheme?: "light" | "dark"): string {
  const { size, radius, d } = iconSmall;
  const { tile, mark: fill } = markColors;
  if (scheme) {
    const [ground, figure] = scheme === "light" ? [tile, fill] : [fill, tile];
    return svg(
      size,
      `<rect width="${size}" height="${size}" rx="${radius}" fill="${ground}"/><path fill="${figure}" d="${d}"/>`,
    );
  }
  return svg(
    size,
    `<style>rect{fill:${tile}}path{fill:${fill}}@media (prefers-color-scheme:dark){rect{fill:${fill}}path{fill:${tile}}}</style>` +
      `<rect width="${size}" height="${size}" rx="${radius}"/><path d="${d}"/>`,
  );
}

/** An SVG document as a data: URL, for an <img> or a <link rel="icon">. */
export function svgDataUrl(document: string): string {
  return `data:image/svg+xml;base64,${btoa(document)}`;
}
