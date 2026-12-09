import { methods } from "./reference/operations.ts";
import type { SearchHit } from "./search.ts";

// The pages someone opened from search, newest first, kept in their browser (localStorage) so the dialog opens on
// them. What's stored is read back defensively: it's the browser's, and may be from an older version or edited.

export const recentKey = "harbinger.docs.search.recent";
export const recentMax = 5;

export type RecentHit = Pick<SearchHit, "id" | "kind" | "title" | "url" | "breadcrumbs" | "method">;

/** A hit put at the front of the list, without its earlier visit, the list kept to recentMax. */
export function addRecent(list: RecentHit[], hit: RecentHit | SearchHit): RecentHit[] {
  const entry: RecentHit = {
    id: hit.id,
    kind: hit.kind,
    title: hit.title,
    url: hit.url,
    breadcrumbs: hit.breadcrumbs,
    ...(hit.method ? { method: hit.method } : {}),
  };
  return [entry, ...list.filter((r) => r.url !== hit.url)].slice(0, recentMax);
}

/** The stored list, keeping only well-formed entries on this site (a path, never another origin). */
export function parseRecent(stored: string | null): RecentHit[] {
  if (!stored) return [];
  let value: unknown;
  try {
    value = JSON.parse(stored);
  } catch {
    return [];
  }
  if (!Array.isArray(value)) return [];
  return value
    .filter(
      (r): r is RecentHit =>
        typeof r === "object" &&
        r !== null &&
        typeof r.id === "string" &&
        typeof r.title === "string" &&
        typeof r.url === "string" &&
        r.url.startsWith("/") &&
        !r.url.startsWith("//") &&
        ["page", "heading", "operation"].includes(r.kind) &&
        Array.isArray(r.breadcrumbs) &&
        r.breadcrumbs.every((c: unknown) => typeof c === "string") &&
        (r.method === undefined || (methods as readonly unknown[]).includes(r.method)),
    )
    .slice(0, recentMax);
}
