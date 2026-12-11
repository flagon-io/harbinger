"use client";

import { SearchIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState, useSyncExternalStore } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { SearchDialogContent, SearchFooter, SearchStandIn } from "@harbinger/ui/components/search-dialog";
import { Dialog, DialogDescription, DialogTitle } from "@harbinger/ui/components/ui/dialog";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";
import { cn } from "@harbinger/ui/lib/utils";
import { tapSize } from "@harbinger/ui/lib/tap";

import { type AskState, isApple, MAX_QUERY } from "@/lib/palette";

import { useCommands } from "./commands";
import type { PalettePanel as Panel } from "./palette-panel";
import { useWorkspacePages, type Viewer } from "./pages";
import { useNoteRecents } from "./use-recents";

// The workspace's command palette (docs/engineering/assistant.md#the-command-palette): the one way in to finding a
// page, an app or a team, and to asking the assistant, in the design system's search dialog, as the docs' search is.
// Opened by the header's Search, the overview's field, or ⌘K (Ctrl K) from any of the workspace's pages
// (CommandsProvider). Every page ships only this: the button, the dialog's frame (@harbinger/ui's search-dialog) and
// the note of each page opened, for Recents. What's inside (palette-panel.tsx: the list, its results, the records'
// calls) is fetched the first time it's wanted, and earlier when it's likely to be: the button hovered or focused, or
// the palette opened. Until it's here, a stand-in with the same box holds its place, and what's typed carries over.

let loaded: typeof Panel | undefined;
let loading: Promise<typeof Panel> | undefined;
function loadPanel(): Promise<typeof Panel> {
  loading ??= import("./palette-panel").then(
    (m) => (loaded = m.PalettePanel),
    (err: unknown) => {
      loading = undefined; // tried again the next time it's wanted
      throw err;
    },
  );
  return loading;
}

const noSubscribe = () => () => {};

/**
 * Whether this browser is on an Apple platform, or null while rendering on the server and hydrating, so the server's
 * markup and the first render agree and the shortcut is filled in just after.
 */
export function useApple(): boolean | null {
  return useSyncExternalStore(
    noSubscribe,
    () => {
      const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
      return isApple(nav.userAgentData?.platform || nav.platform || nav.userAgent);
    },
    () => null,
  );
}

/** ⌘ K or Ctrl K, as this platform has it, beside a field; kept from screen readers: aria-keyshortcuts says it. */
export function ShortcutHint({ apple, className }: { apple: boolean | null; className?: string }) {
  return (
    <KbdGroup aria-hidden className={cn(apple === null && "invisible", className)}>
      <Kbd>{apple ? "⌘" : "Ctrl"}</Kbd>
      <Kbd>K</Kbd>
    </KbdGroup>
  );
}

/** aria-keyshortcuts for the palette's shortcut, as this platform has it. */
export const shortcutKeys = (apple: boolean | null) => (apple ? "Meta+K" : "Control+K");

/** The box's name, the stand-in's and the panel's alike. */
export const label = "Search or ask";

export const placeholder = (ask: AskState) =>
  ask.available ? "Search pages, apps and teams, or ask anything" : "Search pages, apps and teams";

export function CommandPalette({
  slug,
  workspaceId,
  userId,
  viewer,
  ask,
}: {
  slug: string;
  workspaceId: string;
  userId: string;
  viewer: Viewer;
  ask: AskState;
}) {
  const commands = useCommands();
  const router = useRouter();
  const pages = useWorkspacePages(slug, viewer);
  useNoteRecents(userId, workspaceId, slug, pages);
  const apple = useApple();
  const [PalettePanel, setPanel] = useState<typeof Panel | undefined>(() => loaded);
  const open = commands.paletteOpen;

  // Each opening starts from what opened it: an empty box, or what was typed into the overview's field (and anything
  // typed there before the box had focus). Set as it opens, never cleared as it closes, so its last results stay put
  // while it fades out.
  const [query, setQuery] = useState(() => commands.seed.text.slice(0, MAX_QUERY));
  const [seen, setSeen] = useState(commands.seed.at);
  if (commands.seed.at !== seen) {
    setSeen(commands.seed.at);
    setQuery(commands.seed.text.slice(0, MAX_QUERY));
  }

  const preload = () => {
    if (PalettePanel) {
      return;
    }
    loadPanel().then(
      (p) => setPanel(() => p),
      () => {}, // the stand-in stays; the next opening tries again
    );
  };
  useEffect(() => {
    if (open && !PalettePanel) {
      loadPanel().then(
        (p) => setPanel(() => p),
        () => {},
      );
    }
  }, [open, PalettePanel]);

  const close = () => commands.setPaletteOpen(false);
  const go = (href: string) => {
    close();
    router.push(href);
  };

  return (
    <>
      {/* A field's width where there's room for one; on a phone, its icon alone, a finger's size. Named by the word it
          shows, which a phone keeps for screen readers; the shortcut is aria-keyshortcuts', never part of its name. */}
      <Button
        variant="outline"
        aria-haspopup="dialog"
        aria-keyshortcuts={shortcutKeys(apple)}
        className={cn("me-1 text-muted-foreground md:me-2 md:w-52 md:justify-between lg:w-64", tapSize)}
        onClick={() => commands.openPalette()}
        onPointerEnter={preload}
        onFocus={preload}
      >
        <span className="flex items-center gap-2">
          <SearchIcon aria-hidden />
          <span className="max-md:sr-only">Search</span>
        </span>
        <ShortcutHint apple={apple} className="hidden md:flex" />
      </Button>
      {/* A phone's is the whole screen; elsewhere a panel in the top third, its height fixed so it never jumps. */}
      <Dialog
        open={open}
        onOpenChange={(next) => commands.setPaletteOpen(next)}
        onOpenChangeComplete={(next) => {
          if (!next) {
            commands.paletteClosed();
          }
        }}
      >
        <SearchDialogContent data-command-palette="" finalFocus={commands.opener}>
          <DialogTitle className="sr-only">Search or ask</DialogTitle>
          <DialogDescription className="sr-only">
            {ask.available
              ? "Type to find a page, an app or a team, or to ask Ask. "
              : "Type to find a page, an app or a team. "}
            Use the up and down arrow keys to move through the results, Enter to open one,{" "}
            {apple ? "Command" : "Control"} and Enter to open it in a new tab, and Escape to close.
          </DialogDescription>
          {PalettePanel ? (
            <PalettePanel
              slug={slug}
              workspaceId={workspaceId}
              userId={userId}
              pages={pages}
              ask={ask}
              query={query}
              onQueryChange={setQuery}
              onGo={go}
              onAsk={commands.askFromPalette}
              onClose={close}
            />
          ) : (
            <SearchStandIn
              value={query}
              onValueChange={setQuery}
              placeholder={placeholder(ask)}
              label={label}
              maxLength={MAX_QUERY}
              loading="Loading"
              onClose={close}
            />
          )}
          <SearchFooter mod={apple ? "⌘" : "Ctrl"} />
        </SearchDialogContent>
      </Dialog>
    </>
  );
}
