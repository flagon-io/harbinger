import { llmsTxtHeaders } from "@harbinger/config/llms";

import { inOrder, pageMarkdown, treeOrder } from "@/lib/llms";
import { localizeMarkdown } from "@/lib/rehype-hosts";
import { urls } from "@/lib/site";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

export const dynamic = "force-dynamic";

// Every page this environment shows, in full, as markdown, for agents, naming this environment's addresses: each
// page's heading names its own, so a page found in here says where it lives.
export async function GET() {
  const here = urls();
  const pages = inOrder(
    source.getPages().filter((p) => isVisible(p.url)),
    treeOrder(source.getPageTree()),
  );
  const texts = await Promise.all(
    pages.map(async (p) =>
      pageMarkdown(
        here,
        { url: p.url, title: p.data.title },
        localizeMarkdown(await p.data.getText("processed"), repoPath(p), here),
      ),
    ),
  );
  return new Response(texts.join("\n\n"), { headers: llmsTxtHeaders });
}
