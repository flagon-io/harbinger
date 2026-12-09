import { connection } from "next/server";

import { loadEnvironment } from "@harbinger/config";
import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

import { cardHeaders, memo, pageCard, plainText } from "@/lib/cards";
import { loadReference } from "@/lib/reference/load";
import { referenceOverview } from "@/lib/reference/pages";

// A group's card: its name and what it's for, from the running API's document, as its page is. Drawn as it's first
// asked for. A group the API doesn't have is 404; while the document can't be read, the reference's own card stands
// in, uncached, as the page shows its apology.
export const alt = "A group of Harbinger's API reference";
export const size = ogSize;
export const contentType = ogContentType;

const drawn = memo<ArrayBuffer>();

export default async function Image({ params }: { params: Promise<{ group: string }> }) {
  await connection();
  const { group: slug } = await params;
  const environment = loadEnvironment(process.env);
  const reference = await loadReference();
  if (!reference) {
    return ogImage(pageCard({ ...referenceOverview, section: "API" }, environment));
  }
  const group = reference.groups.find((g) => g.slug === slug);
  if (!group) return new Response("Not found", { status: 404 });
  const card = pageCard(
    { title: group.name, description: plainText(group.description), section: "API reference" },
    environment,
  );
  // Kept by what it says, not its address alone: the API can be deployed, and its groups change, under a running site.
  const key = JSON.stringify(card);
  return new Response(await drawn(key, async () => (await ogImage(card)).arrayBuffer()), {
    headers: cardHeaders,
  });
}
