import { createFromSource } from "fumadocs-core/search/server";

import { loadReference } from "@/lib/reference/load";
import { searchReference } from "@/lib/reference/search";
import { source } from "@/lib/source";
import { isVisible } from "@/lib/team";

const search = createFromSource(source);

// The site's search: its pages, leaving out what this environment doesn't show (the team's sections in production),
// then the API reference's groups and operations, read from the running API. Without the API, the pages alone.
export async function GET(request: Request) {
  const res = await search.GET(request);
  const results: unknown = await res.json();
  if (!Array.isArray(results)) return Response.json(results, { status: res.status });
  const pages = results.filter((r: { url: string }) => isVisible(r.url.split("#")[0]));
  const query = new URL(request.url).searchParams.get("query") ?? "";
  const reference = query.trim() ? await loadReference() : null;
  return Response.json([...pages, ...(reference ? searchReference(reference.groups, query) : [])]);
}
