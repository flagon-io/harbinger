// The pages a person opened lately in a workspace, for the command palette and the overview's Recents
// (docs/engineering/assistant.md#recents). They're kept in the browser, under a key that names the person and the
// workspace, so nobody sees another's, and each workspace has its own; signing out forgets every one. What's kept is
// each page's path under the workspace, never its address, so a renamed workspace keeps its recents, and the pages
// are named afresh from the palette's own list, which only has what the person may still open. Kept free of Next.js
// and React so node --test runs it as it is. It imports nothing but types: the account menu, on every signed-in page,
// forgets them on signing out, and carries this alone.

import type { PalettePage } from "./palette.ts";

/** How many recent pages the palette and the overview show. */
export const MAX_RECENTS = 6;

/** What every recents key starts with: signing out removes them all. */
export const RECENTS_PREFIX = "harbinger:recents:";

/** The key a person's recents in one workspace are kept under, by their IDs: never shared between them. */
export function recentsKey(userId: string, workspaceId: string): string {
  return `${RECENTS_PREFIX}${userId}:${workspaceId}`;
}

/** The kept list, read back: paths, each once, newest first. Anything that isn't one is nothing. */
export function parseRecents(raw: string | null): string[] {
  if (!raw) {
    return [];
  }
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(value)) {
    return [];
  }
  const paths = value.filter((v): v is string => typeof v === "string" && !v.startsWith("/") && v.length <= 200);
  return [...new Set(paths)].slice(0, MAX_RECENTS * 2);
}

/**
 * The list with a page opened now: first, and only once. Twice the palette's share is kept, so a page someone loses
 * access to leaves room for the next.
 */
export function addRecent(list: readonly string[], path: string): string[] {
  return [path, ...list.filter((p) => p !== path)].slice(0, MAX_RECENTS * 2);
}

/**
 * The page of the palette's whose path the page at pathname is, or is under (whole segments), the longest. null for
 * an address under none, and for the overview, where everyone starts: a page that isn't in the palette isn't a recent
 * one. A team's page is under Teams, a webhook's under Webhooks.
 */
export function recentPathFor(
  pages: readonly Pick<PalettePage, "path">[],
  slug: string,
  pathname: string,
): string | null {
  const base = `/${slug}`;
  if (!pathname.startsWith(`${base}/`)) {
    return null;
  }
  const rest = pathname.slice(base.length).replace(/^\/+|\/+$/g, "");
  let best: string | null = null;
  for (const { path } of pages) {
    const under = path !== "" && (rest === path || rest.startsWith(`${path}/`));
    if (under && (best === null || path.length > best.length)) {
      best = path;
    }
  }
  return best;
}

/** Forgets every person's recents in this browser, as signing out does. */
export function forgetRecents(storage: Pick<Storage, "length" | "key" | "removeItem">): void {
  const keys: string[] = [];
  for (let i = 0; i < storage.length; i++) {
    const key = storage.key(i);
    if (key?.startsWith(RECENTS_PREFIX)) {
      keys.push(key);
    }
  }
  for (const key of keys) {
    storage.removeItem(key);
  }
}

/** Forgets every person's recents in this browser's own storage, as signing out does; nothing where it's turned off. */
export function forgetRecentsHere(): void {
  try {
    forgetRecents(globalThis.localStorage);
  } catch {
    // storage turned off: there's nothing kept to forget
  }
}
