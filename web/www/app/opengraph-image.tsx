import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { card, cardAlt, pages } from "@/lib/pages";

// The home page's card, and every page's without one of its own. Static, so it's drawn once, at build.
export const alt = cardAlt(pages.home);
export const size = ogSize;
export const contentType = ogContentType;

export default function Image() {
  return ogImage(card(pages.home));
}
