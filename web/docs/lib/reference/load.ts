import type * as PageTree from "fumadocs-core/page-tree";

import { log } from "@harbinger/config/log";

import { type Document, getDocument } from "./document";
import { type Group, groups } from "./operations";

export type Reference = { doc: Document; groups: Group[] };

// The reference, or null when the API can't be read just now: a page says so rather than failing, and the rest of
// the site carries on without it. The error goes to the server's log, never to the reader.
export async function loadReference(): Promise<Reference | null> {
  try {
    const doc = await getDocument();
    return { doc, groups: groups(doc) };
  } catch (err) {
    log("ERROR", "reading the API's OpenAPI document", { error: err instanceof Error ? err : String(err) });
    return null;
  }
}

// The API section's pages with the reference's own under its link: an overview, then a page for each group of
// operations. Without the reference, the link alone.
export function withReference(nodes: PageTree.Node[], reference: Reference | null): PageTree.Node[] {
  if (!reference) return nodes;
  return nodes.map((node) =>
    node.type === "page" && node.url === "/api/reference"
      ? {
          type: "folder",
          name: "Reference",
          index: { type: "page", name: "Overview", url: "/api/reference" },
          children: reference.groups.map((g) => ({
            type: "page" as const,
            name: g.name,
            url: `/api/reference/${g.slug}`,
          })),
        }
      : node,
  );
}
