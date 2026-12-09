// A new avatar, as the browser makes it before it's uploaded: a square cut from the middle of a picture, zoomed in to
// frame it, at one size. Kept free of Next.js and the DOM so node --test runs it as it is.

/** The pictures someone can choose: what a browser can draw. What's uploaded is always WebP (PNG where it can't). */
export const AVATAR_ACCEPT = "image/png,image/jpeg,image/webp,image/gif";

/** The side of the square uploaded, in pixels: sharp at the largest size it's shown (176px), at twice the density. */
export const AVATAR_SIDE = 512;

/** The most the API takes for a picture: 1 MiB. */
export const AVATAR_MAX_BYTES = 1024 * 1024;

/** The largest picture taken to crop from, before it's made small: a phone's photo, comfortably. */
export const AVATAR_SOURCE_MAX_BYTES = 20 * 1024 * 1024;

/** How far in someone may zoom: up to three times. */
export const AVATAR_MAX_ZOOM = 3;

/**
 * The square of a width × height picture shown at zoom (1 is the largest square that fits; 2, half its side): its
 * left, top and side, in the picture's pixels, centred. A zoom out of range is brought into it.
 */
export function cropSquare(width: number, height: number, zoom: number): { x: number; y: number; side: number } {
  const z = Math.min(Math.max(Number.isFinite(zoom) ? zoom : 1, 1), AVATAR_MAX_ZOOM);
  const side = Math.min(width, height) / z;
  return { x: (width - side) / 2, y: (height - side) / 2, side };
}

/**
 * Why a picture can't be used, before anything is drawn, or undefined when it can: one that isn't a picture, or one
 * too large to work with.
 */
export function unusablePicture(file: { type: string; size: number }): string | undefined {
  if (!AVATAR_ACCEPT.split(",").includes(file.type)) {
    return "Choose a PNG, JPEG, WebP or GIF picture.";
  }
  if (file.size > AVATAR_SOURCE_MAX_BYTES) {
    return "That picture is too large. Choose one under 20 MB.";
  }
  return undefined;
}
