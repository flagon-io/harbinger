import { loadEnvironment } from "@harbinger/config";

import { localizeMarkdown } from "@/lib/rehype-hosts";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

export const dynamic = "force-dynamic";

// Every page this environment shows, in full, as markdown, for agents, naming this environment's addresses.
export async function GET() {
  const environment = loadEnvironment(process.env);
  const pages = source.getPages().filter((p) => isVisible(p.url));
  const texts = await Promise.all(
    pages.map(
      async (p) =>
        `# ${p.data.title} (${p.url})\n\n${localizeMarkdown(await p.data.getText("processed"), repoPath(p), environment)}`,
    ),
  );
  return new Response(texts.join("\n\n"), { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
}
