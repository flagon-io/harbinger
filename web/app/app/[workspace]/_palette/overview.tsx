"use client";

import { HistoryIcon, SearchIcon } from "lucide-react";
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";
import Link from "next/link";
import type { KeyboardEvent } from "react";

import { type AskState, trailOf, typedCharacter } from "@/lib/palette";
import { MAX_RECENTS } from "@/lib/recents";

import { useCommands } from "./commands";
import { placeholder, shortcutKeys, ShortcutHint, useApple } from "./palette";
import { useWorkspacePages, type Viewer } from "./pages";
import { useRecents } from "./use-recents";

// The overview's ways into the command palette (docs/engineering/assistant.md#the-overview): its field, which is the
// palette's own, and the pages opened lately, which are the palette's Recents.

/**
 * The palette's field, large, in the page: clicking it, or typing into it, opens the palette, what's typed carried into
 * its box. It's a button that looks like the field it opens, named by what it shows.
 */
export function OverviewSearch({ ask }: { ask: AskState }) {
  const { openPalette } = useCommands();
  const apple = useApple();
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    // A character, typed: the palette opens with it. Space and Enter press the button, as any button's do.
    const typed = e.nativeEvent.isComposing ? null : typedCharacter(e);
    if (typed !== null) {
      e.preventDefault();
      openPalette(typed);
    }
  };
  return (
    <button
      type="button"
      aria-haspopup="dialog"
      aria-keyshortcuts={shortcutKeys(apple)}
      onClick={() => openPalette()}
      onKeyDown={onKeyDown}
      className="flex h-14 w-full items-center gap-3 rounded-xl border border-input bg-background px-4 text-start text-base text-muted-foreground shadow-xs transition-[color,box-shadow,background-color] outline-none hover:bg-muted/50 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 dark:bg-input/30"
    >
      <SearchIcon aria-hidden className="size-5 shrink-0" />
      <span className="min-w-0 flex-1 truncate">{placeholder(ask)}</span>
      <ShortcutHint apple={apple} className="hidden sm:flex" />
    </button>
  );
}

/**
 * The pages this person opened lately in the workspace, newest first, each with where it sits: the palette's Recents,
 * as links. Before any, it says they'll be here. Kept in this browser (lib/recents.ts), so they're drawn once the
 * page is in it.
 */
export function RecentPages({
  slug,
  workspaceId,
  userId,
  viewer,
}: {
  slug: string;
  workspaceId: string;
  userId: string;
  viewer: Viewer;
}) {
  const pages = useWorkspacePages(slug, viewer);
  const paths = useRecents(userId, workspaceId);
  const byPath = new Map(pages.map((p) => [p.path, p]));
  const recent = paths.flatMap((path) => byPath.get(path) ?? []).slice(0, MAX_RECENTS);
  if (recent.length === 0) {
    return <p className="text-sm text-muted-foreground">The pages you open in this workspace are listed here.</p>;
  }
  return (
    <ul className="flex flex-col">
      {recent.map((page) => (
        <li key={page.path}>
          <Link
            href={`/${slug}/${page.path}`}
            className={cn(
              "-mx-2 flex items-center gap-3 rounded-md px-2 py-1.5 text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50",
              tapHeight,
            )}
          >
            <HistoryIcon aria-hidden className="size-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">{trailOf(page)}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
