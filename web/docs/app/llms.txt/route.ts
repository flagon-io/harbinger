import { llmsTxtHeaders } from "@harbinger/config/llms";

import { docsLlmsTxt, inOrder, treeOrder } from "@/lib/llms";
import { urls } from "@/lib/site";
import { source } from "@/lib/source";
import { visibleSections } from "@/lib/team";

export const dynamic = "force-dynamic";

// The index of every page this environment shows, by section, in its sidebar's order, for agents (lib/llms.ts): the
// team's sections only where they show, never in production.
export function GET() {
  const pages = source.getPages().map((p) => ({ url: p.url, title: p.data.title, description: p.data.description }));
  const ordered = inOrder(pages, treeOrder(source.getPageTree()));
  return new Response(docsLlmsTxt(urls(), visibleSections(), ordered), { headers: llmsTxtHeaders });
}
