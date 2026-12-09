import { loadEnvironment, localizeText, productionText } from "@harbinger/config";
import { createFromSource } from "fumadocs-core/search/server";

import gallery from "@/generated/emails/index.json";
import { emailRecords } from "@/lib/emails";
import { loadReference } from "@/lib/reference/load";
import { searchReference } from "@/lib/reference/search";
import { literalHostPages } from "@/lib/rehype-hosts";
import { groupResults, type IndexRecord, localizeGroups, type PageInfo } from "@/lib/search";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

const search = createFromSource(source);

// Each page's title and its headings' text by anchor, read once: the index names a paragraph's heading only by its
// anchor, and the dialog shows its text.
let pages: Promise<Map<string, PageInfo>> | undefined;
function pageInfo(): Promise<Map<string, PageInfo>> {
  pages ??= Promise.all(
    source.getPages().map(async (page): Promise<[string, PageInfo]> => {
      const data = page.data as { title?: string; description?: string; structuredData?: unknown };
      const structured = (
        typeof data.structuredData === "function" ? await data.structuredData() : data.structuredData
      ) as { headings?: { id: string; content: string }[] } | undefined;
      const headings = Object.fromEntries((structured?.headings ?? []).map((h) => [h.id, h.content]));
      return [page.url, { title: data.title ?? page.url, description: data.description, headings }];
    }),
  ).then((entries) => new Map(entries));
  return pages;
}

// The pages that keep their addresses as written (lib/rehype-hosts.ts), by their URL.
let literal: Set<string> | undefined;
function literalUrls(): Set<string> {
  literal ??= new Set(
    source
      .getPages()
      .filter((p) => literalHostPages.has(repoPath(p)))
      .map((p) => p.url),
  );
  return literal;
}

// The site's search, grouped by section as the dialog shows it (lib/search.ts): its pages, leaving out what this
// environment doesn't show (the team's sections in production), and the emails, each the gallery's page showing it;
// then the API reference's groups and operations, read from the running API. Without the API, the pages alone.
//
// It speaks this environment's addresses, as the pages do. The index holds production's, as the pages are written, so
// the query is searched with production's in place of this environment's, and the results name this environment's.
export async function GET(request: Request) {
  const environment = loadEnvironment(process.env);
  const typed = (new URL(request.url).searchParams.get("query") ?? "").trim();
  if (!typed) return Response.json({ query: typed, groups: [] });
  const query = productionText(typed, environment);
  const [records, info, reference] = await Promise.all([
    search.search(query, { limit: 60 }) as Promise<IndexRecord[]>,
    pageInfo(),
    loadReference(),
  ]);
  const visible = [...records.filter((r) => isVisible(r.url.split("#")[0])), ...emailRecords(gallery.emails, query)];
  const operations = reference ? searchReference(reference.groups, query) : [];
  const groups = groupResults(visible, operations, query, (url) => info.get(url));
  const literals = literalUrls();
  return Response.json({
    query: typed,
    groups: localizeGroups(groups, (text, page) => (literals.has(page) ? text : localizeText(text, environment))),
  });
}
