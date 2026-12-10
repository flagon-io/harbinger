import { llmsLinkHeader, markdownHeaders } from "@harbinger/config/llms";

import { pageMarkdown } from "@/lib/llms";
import { localizeMarkdown } from "@/lib/rehype-hosts";
import { urls } from "@/lib/site";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

export const dynamic = "force-dynamic";

// A page as markdown, at its own address with .md (/get-started.md, rewritten here by next.config.mjs), naming this
// environment's addresses, as the page does, and pointing to the llms.txt that covers it.
export async function GET(_req: Request, { params }: RouteContext<"/llms.mdx/[...path]">) {
  const { path } = await params;
  const slugs = path.map(decodeURIComponent);
  slugs[slugs.length - 1] = slugs[slugs.length - 1].replace(/\.(md|txt)$/, "");
  const page = source.getPage(slugs);
  if (!page || !isVisible(page.url)) return new Response("Not found", { status: 404 });
  const here = urls();
  const markdown = localizeMarkdown(await page.data.getText("processed"), repoPath(page), here);
  return new Response(pageMarkdown(here, { url: page.url, title: page.data.title }, markdown), {
    headers: { ...markdownHeaders, Link: llmsLinkHeader(`${here.docs}/llms.txt`) },
  });
}
