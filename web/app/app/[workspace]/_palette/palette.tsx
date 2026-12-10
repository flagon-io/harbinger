"use client";

import { ArrowDownIcon, ArrowUpIcon, CornerDownLeftIcon, SearchIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type ReactNode, useEffect, useState, useSyncExternalStore } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@harbinger/ui/components/ui/dialog";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { cn } from "@harbinger/ui/lib/utils";

import { type AskState, isApple, MAX_QUERY } from "@/lib/palette";

import { useCommands } from "./commands";
import type { PalettePanel as Panel } from "./palette-panel";
import { useWorkspacePages, type Viewer } from "./pages";
import { useNoteRecents } from "./use-recents";

// The workspace's command palette (docs/engineering/assistant.md#the-command-palette): the one way in to finding a
// page, an app or a team, and to asking the assistant. Opened by the header's Search, the overview's field, or ⌘K
// (Ctrl K) from any of the workspace's pages (CommandsProvider). Every page ships only this: the button, the dialog's frame and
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
        className="me-1 size-11 text-muted-foreground md:me-2 md:h-8 md:w-52 md:justify-between lg:w-64"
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
        <DialogContent
          data-command-palette=""
          showCloseButton={false}
          finalFocus={commands.opener}
          className="top-0 left-0 flex h-dvh max-w-none translate-0 flex-col gap-0 overflow-hidden rounded-none p-0 shadow-2xl sm:top-[12vh] sm:left-1/2 sm:h-[min(32rem,76vh)] sm:max-w-xl sm:-translate-x-1/2 sm:rounded-xl"
        >
          <DialogTitle className="sr-only">Search or ask</DialogTitle>
          <DialogDescription className="sr-only">
            {ask.available
              ? "Type to find a page, an app or a team, or to ask Ask. "
              : "Type to find a page, an app or a team. "}
            Use the up and down arrow keys to move through the results, Enter to choose one, and Escape to close.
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
            <PaletteStandIn ask={ask} query={query} onQueryChange={setQuery} onClose={close} />
          )}
          <PaletteFooter />
        </DialogContent>
      </Dialog>
    </>
  );
}

/** The row the palette's box sits in: the box, then Cancel on a phone, which has no Escape, and Esc's hint elsewhere.
 */
export function PaletteRow({ onClose, children }: { onClose: () => void; children: ReactNode }) {
  return (
    <div className="flex items-center gap-2 border-b pe-3 sm:pe-4">
      <div className="min-w-0 flex-1">{children}</div>
      <Button variant="ghost" className="h-11 sm:hidden" onClick={onClose}>
        Cancel
      </Button>
      <Kbd aria-hidden className="hidden sm:inline-flex">
        Esc
      </Kbd>
    </div>
  );
}

/**
 * What the palette shows while its panel loads, the first time it opens: a box that takes what's typed (the panel picks
 * it up), and that it's loading.
 */
function PaletteStandIn({
  ask,
  query,
  onQueryChange,
  onClose,
}: {
  ask: AskState;
  query: string;
  onQueryChange: (query: string) => void;
  onClose: () => void;
}) {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <PaletteRow onClose={onClose}>
        {/* The same box as the panel's, drawn without it: its height, padding, icon and type. */}
        <div className="flex h-14 items-center gap-2 ps-4">
          <SearchIcon className="size-4 shrink-0 opacity-50" aria-hidden />
          <input
            value={query}
            maxLength={MAX_QUERY}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder={placeholder(ask)}
            aria-label="Search or ask"
            className="w-full min-w-0 bg-transparent text-base outline-hidden placeholder:text-muted-foreground sm:text-sm"
          />
        </div>
      </PaletteRow>
      <p role="status" className="flex items-center gap-2 p-4 text-sm text-muted-foreground">
        <Spinner aria-hidden="true" />
        Loading
      </p>
    </div>
  );
}

/** The keys, below the results, on screens that have a keyboard. */
function PaletteFooter() {
  return (
    <footer className="hidden items-center gap-4 border-t px-4 py-2.5 text-xs text-muted-foreground sm:flex">
      <Hint keys={[<ArrowUpIcon key="up" aria-label="Up" />, <ArrowDownIcon key="down" aria-label="Down" />]}>
        to move
      </Hint>
      <Hint keys={[<CornerDownLeftIcon key="enter" aria-label="Enter" />]}>to choose</Hint>
      <Hint keys={["Esc"]}>to close</Hint>
    </footer>
  );
}

function Hint({ keys, children }: { keys: ReactNode[]; children: ReactNode }) {
  return (
    <span className="flex items-center gap-1.5">
      <KbdGroup>
        {keys.map((k, i) => (
          <Kbd key={i}>{k}</Kbd>
        ))}
      </KbdGroup>
      {children}
    </span>
  );
}
