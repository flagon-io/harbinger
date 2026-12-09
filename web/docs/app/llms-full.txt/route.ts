import { source } from "@/lib/source";
import { isVisible } from "@/lib/team";

export const dynamic = "force-dynamic";

// Every page this environment shows, in full, as markdown, for agents.
export async function GET() {
  const pages = source.getPages().filter((p) => isVisible(p.url));
  const texts = await Promise.all(
    pages.map(async (p) => `# ${p.data.title} (${p.url})\n\n${await p.data.getText("processed")}`),
  );
  return new Response(texts.join("\n\n"), { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
}
