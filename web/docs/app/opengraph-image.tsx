import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { siteCard } from "@/lib/cards";
import { defaultImage } from "@/lib/metadata";

// The site's card: the home page's, and every page's without one of its own. Static, so it's drawn once, at build.
export const alt = defaultImage.alt;
export const size = ogSize;
export const contentType = ogContentType;

export default function Image() {
  return ogImage(siteCard);
}
