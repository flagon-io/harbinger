import { type Group, type Method, methods } from "./operations.ts";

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

/**
 * Whether a path is an operation's whole path: every segment the same, a parameter's ({workspaceId}) standing for any
 * one, so /workspaces is POST /workspaces's path and never /workspaces/{workspaceId}'s.
 */
export function pathMatches(template: string, path: string): boolean {
  const segments = (p: string) =>
    p
      .toLowerCase()
      .replace(/(.)\/+$/, "$1")
      .split("/");
  const want = segments(template);
  const got = segments(path);
  return want.length === got.length && want.every((s, i) => s === got[i] || (/^\{[^}]+\}$/.test(s) && got[i] !== ""));
}

// The reference's part of the site's search: each group, and each operation, whose words hold every word of the
// query, by its name, method and path, and what it does. A method in the query is the operation's method, and a path
// its whole path (pathMatches), never words found elsewhere: POST /workspaces finds the one operation. Names that
// match come first.
export function searchReference(groups: Group[], query: string, limit = 8): OperationResult[] {
  const all = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (all.length === 0) return [];
  const method = all.find((w): w is Method => (methods as readonly string[]).includes(w));
  const path = all.find((w) => w.startsWith("/"));
  const words = all.filter((w) => w !== method && w !== path);
  const scored: { score: number; result: OperationResult }[] = [];
  const matches = (text: string) => words.every((w) => text.includes(w));
  for (const group of groups) {
    const url = `/api/reference/${group.slug}`;
    const groupName = group.name.toLowerCase();
    if (!method && !path && matches(`${groupName} ${group.description ?? ""}`.toLowerCase())) {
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
      if ((method && op.method !== method) || (path && !pathMatches(op.path, path))) continue;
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
