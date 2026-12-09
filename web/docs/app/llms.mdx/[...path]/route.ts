import { loadEnvironment } from "@harbinger/config";

import { localizeMarkdown } from "@/lib/rehype-hosts";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

export const dynamic = "force-dynamic";

// A page as markdown, at its own address with .md (/get-started.md, rewritten here by next.config.mjs), naming this
// environment's addresses, as the page does.
export async function GET(_req: Request, { params }: RouteContext<"/llms.mdx/[...path]">) {
  const { path } = await params;
  const slugs = path.map(decodeURIComponent);
  slugs[slugs.length - 1] = slugs[slugs.length - 1].replace(/\.(md|txt)$/, "");
  const page = source.getPage(slugs);
  if (!page || !isVisible(page.url)) return new Response("Not found", { status: 404 });
  const markdown = localizeMarkdown(await page.data.getText("processed"), repoPath(page), loadEnvironment(process.env));
  const text = `# ${page.data.title} (${page.url})\n\n${markdown}`;
  return new Response(text, { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
}
