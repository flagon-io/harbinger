"use client";

import { usePathname } from "next/navigation";
import { useEffect, useSyncExternalStore } from "react";

import type { PalettePage } from "@/lib/palette";
import { addRecent, parseRecents, recentPathFor, recentsKey } from "@/lib/recents";

// A person's recent pages in a workspace (lib/recents.ts), in the browser's storage: read wherever they're shown (the
// palette, the overview's Recents), noted as pages are opened (useNoteRecents, the palette's, on every page), and
// shown afresh in each as they change, in this tab or another.

const changed = "harbinger:recents";

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null; // storage turned off: no recents, and everything else the same
  }
}

function subscribe(onChange: () => void) {
  window.addEventListener("storage", onChange);
  window.addEventListener(changed, onChange);
  return () => {
    window.removeEventListener("storage", onChange);
    window.removeEventListener(changed, onChange);
  };
}

/** The paths of the pages this person opened lately in the workspace, newest first; none rendering on a server. */
export function useRecents(userId: string, workspaceId: string): string[] {
  const key = recentsKey(userId, workspaceId);
  const raw = useSyncExternalStore(
    subscribe,
    () => read(key),
    () => null,
  );
  return parseRecents(raw);
}

/** Notes each page of the palette's this person opens in the workspace as their most recent. */
export function useNoteRecents(userId: string, workspaceId: string, slug: string, pages: readonly PalettePage[]) {
  const pathname = usePathname();
  const path = recentPathFor(pages, slug, pathname);
  const key = recentsKey(userId, workspaceId);
  useEffect(() => {
    if (path === null) {
      return;
    }
    try {
      localStorage.setItem(key, JSON.stringify(addRecent(parseRecents(localStorage.getItem(key)), path)));
      window.dispatchEvent(new Event(changed));
    } catch {
      // storage full or turned off: nothing is noted
    }
  }, [key, path]);
}
