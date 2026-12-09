"use client";

import type * as PageTree from "fumadocs-core/page-tree";
import { useEffect, useSyncExternalStore } from "react";

// A page's own sidebar, handed to the phone's menu, which lives in the header and so can't be given it: the API's pages
// list the reference's too, read from the running API by the page, never by every page's header. Without one (the
// home page, or a page that has none) the menu falls back to the section's pages from the tree.
export type MenuPages = { section: string; nodes: PageTree.Node[] };

let current: MenuPages | null = null;
const listeners = new Set<() => void>();

function set(next: MenuPages | null) {
  current = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Hands this page's sidebar to the menu while the page is shown. */
export function useShareMenuPages(section: string | undefined, nodes: PageTree.Node[]) {
  useEffect(() => {
    if (!section) return;
    set({ section, nodes });
    return () => set(null);
  }, [section, nodes]);
}

/** The sidebar the page showing has handed over, if any. */
export function useMenuPages(): MenuPages | null {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => null,
  );
}
