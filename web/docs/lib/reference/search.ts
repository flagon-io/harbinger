import type { Group, Method } from "./operations.ts";

export interface OperationResult {
  id: string;
  type: "page" | "heading";
  content: string;
  breadcrumbs: string[];
  url: string;
  /** what it does, or the group's description: the search's snippet */
  description?: string;
  /** an operation's method and path, for its badge; a group has neither */
  method?: Method;
  path?: string;
}

// The reference's part of the site's search: each group, and each operation, whose words hold every word of the
// query, by its name, method and path, and what it does. Names that match come first.
export function searchReference(groups: Group[], query: string, limit = 8): OperationResult[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const scored: { score: number; result: OperationResult }[] = [];
  const matches = (text: string) => words.every((w) => text.includes(w));
  for (const group of groups) {
    const url = `/api/reference/${group.slug}`;
    const groupName = group.name.toLowerCase();
    if (matches(`${groupName} ${group.description ?? ""}`.toLowerCase())) {
      scored.push({
        score: matches(groupName) ? 2 : 0,
        result: {
          id: url,
          type: "page",
          content: group.name,
          breadcrumbs: ["API reference"],
          url,
          description: group.description,
        },
      });
    }
    for (const op of group.operations) {
      const name = op.summary.toLowerCase();
      const text = `${name} ${op.method} ${op.path} ${op.id} ${groupName} ${op.description ?? ""}`.toLowerCase();
      if (!matches(text)) continue;
      scored.push({
        score: matches(name) ? 3 : matches(`${op.method} ${op.path}`.toLowerCase()) ? 2 : 1,
        result: {
          id: `${url}#${op.id}`,
          type: "heading",
          content: `${op.summary} · ${op.method.toUpperCase()} ${op.path}`,
          breadcrumbs: ["API reference", group.name],
          url: `${url}#${op.id}`,
          description: op.description,
          method: op.method,
          path: op.path,
        },
      });
    }
  }
  return scored
    .sort((a, b) => b.score - a.score)
    .slice(0, limit)
    .map((s) => s.result);
}
