import { connection } from "next/server";

import { loadEnvironment } from "@harbinger/config";
import { ogImage } from "@harbinger/ui/lib/og-image";

import { cardHeaders, memo, pageCard } from "@/lib/cards";
import { sectionOf } from "@/lib/sections";
import { source } from "@/lib/source";
import { isVisible } from "@/lib/team";

// Every page's card, at /og/<the page's path> (lib/cards.ts, cardUrl): its section, its title and its description, from its front
// matter. A route of its own rather than an opengraph-image file beside the page, which Next won't put under a
// catch-all. Drawn as it's first asked for, never at build: whether a team page shows is decided by the environment the
// server runs in (lib/team.ts), so in production a team page's card is 404, as the page is (the proxy says so first).
const drawn = memo<ArrayBuffer>();

export async function GET(_request: Request, { params }: RouteContext<"/og/[...slug]">) {
  await connection();
  const page = source.getPage((await params).slug);
  if (!page || !isVisible(page.url)) return new Response("Not found", { status: 404 });
  const card = pageCard(
    {
      title: page.data.title,
      description: page.data.description,
      section: sectionOf(page.url)?.title,
    },
    loadEnvironment(process.env),
  );
  return new Response(await drawn(page.url, async () => (await ogImage(card)).arrayBuffer()), {
    headers: cardHeaders,
  });
}
