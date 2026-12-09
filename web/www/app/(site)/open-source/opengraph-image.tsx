import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { card, cardAlt, pages } from "@/lib/pages";

// This page's card (lib/pages.ts). Static, so it's drawn once, at build.
export const alt = cardAlt(pages.openSource);
export const size = ogSize;
export const contentType = ogContentType;

export default function Image() {
  return ogImage(card(pages.openSource));
}
