import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { pageCard } from "@/lib/cards";
import { referenceOverview } from "@/lib/reference/pages";

// The reference's front page's card. Static, so it's drawn once, at build.
export const alt = "Harbinger's API reference";
export const size = ogSize;
export const contentType = ogContentType;

export default function Image() {
  return ogImage(pageCard({ ...referenceOverview, section: "API" }));
}
