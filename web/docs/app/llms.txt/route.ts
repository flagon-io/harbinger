import { source } from "@/lib/source";
import { visibleSections } from "@/lib/team";

export const dynamic = "force-dynamic";

// The index of every page this environment shows, by section, for agents (llmstxt.org).
export function GET() {
  const lines = ["# Harbinger Docs", ""];
  for (const section of visibleSections()) {
    lines.push(`## ${section.title}`, "");
    for (const page of source.getPages()) {
      if (page.url === section.url || page.url.startsWith(`${section.url}/`)) {
        lines.push(`- [${page.data.title}](${page.url}.md): ${page.data.description ?? ""}`);
      }
    }
    lines.push("");
  }
  return new Response(lines.join("\n"), { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}
