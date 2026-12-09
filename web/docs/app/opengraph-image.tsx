import { connection } from "next/server";

import { loadEnvironment } from "@harbinger/config";
import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { cardHeaders, memo, siteCard } from "@/lib/cards";
import { defaultImage } from "@/lib/metadata";

// The site's card: the home page's, and every page's without one of its own. It names this environment's docs, so
// it's drawn as it's first asked for, never at build, and served from memory after.
export const alt = defaultImage.alt;
export const size = ogSize;
export const contentType = ogContentType;

const drawn = memo<ArrayBuffer>();

export default async function Image() {
  await connection();
  const card = siteCard(loadEnvironment(process.env));
  return new Response(await drawn("/", async () => (await ogImage(card)).arrayBuffer()), { headers: cardHeaders });
}
