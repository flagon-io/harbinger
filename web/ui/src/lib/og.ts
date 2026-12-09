// The Open Graph card's measures (lib/og-image draws it): its size, and how its words are fitted to it. Kept
// free of Next.js, so node --test runs it as it is.

/** The size every network expects: 1.91 to 1. */
export const ogSize = { width: 1200, height: 630 } as const;
export const ogContentType = "image/png";

/** The title's size in pixels, by its length: the shorter, the larger, so a long one still fits in three lines. */
export function titleSize(title: string): number {
  const n = title.length;
  if (n <= 18) return 136;
  if (n <= 32) return 112;
  if (n <= 56) return 88;
  return 72;
}

/** text, its whitespace collapsed, cut at a word to at most max characters, with an ellipsis when it was cut. */
export function clip(text: string, max: number): string {
  const t = text.replace(/\s+/g, " ").trim();
  if (t.length <= max) return t;
  const cut = t.slice(0, max - 1);
  // Cut where a word ends: here, if the next character is a space; otherwise at the last space before.
  const word = t[max - 1] === " " ? cut.length : cut.lastIndexOf(" ");
  return `${(word > max / 2 ? cut.slice(0, word) : cut).replace(/[\s,;:.]+$/, "")}…`;
}
