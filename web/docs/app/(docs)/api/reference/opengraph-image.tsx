import { connection } from "next/server";

import { loadEnvironment } from "@harbinger/config";
import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { cardHeaders, memo, pageCard } from "@/lib/cards";
import { referenceOverview } from "@/lib/reference/pages";

// The reference's front page's card. It names this environment's docs, so it's drawn as it's first asked for, never
// at build, and served from memory after.
export const alt = "Harbinger's API reference";
export const size = ogSize;
export const contentType = ogContentType;

const drawn = memo<ArrayBuffer>();

export default async function Image() {
  await connection();
  const card = pageCard({ ...referenceOverview, section: "API" }, loadEnvironment(process.env));
  return new Response(await drawn("/api/reference", async () => (await ogImage(card)).arrayBuffer()), {
    headers: cardHeaders,
  });
}
