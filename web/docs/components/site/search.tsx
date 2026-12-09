"use client";

import { SearchIcon } from "lucide-react";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@harbinger/ui/components/ui/dialog";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";
import { cn } from "@harbinger/ui/lib/utils";

import { isApple } from "@/lib/platform";
import type { Section } from "@/lib/sections";

import type { SearchPanel as Panel } from "./search-panel";
import { SearchFooter, SearchStandIn } from "./search-shell";

// Search, in a dialog: the button in the header, or ⌘K on Apple's platforms and Ctrl K elsewhere, from anywhere.
// Every page ships only this: the button, the shortcut and the dialog's frame. What's inside (search-panel.tsx: the
// command list, the result shaping, the recents) is fetched the first time it's wanted, and earlier when it's likely
// to be: the button hovered, touched or focused, or the shortcut pressed. If it isn't here yet when the dialog opens,
// a stand-in with the same search box and the results' skeleton holds its place, and what's typed carries over.

let loaded: typeof Panel | undefined;
let loading: Promise<typeof Panel> | undefined;
function loadPanel(): Promise<typeof Panel> {
  loading ??= import("./search-panel").then(
    (m) => (loaded = m.SearchPanel),
    (err: unknown) => {
      loading = undefined; // tried again the next time it's wanted
      throw err;
    },
  );
  return loading;
}

// Whether this browser is on an Apple platform, or null while rendering on the server and hydrating, so the server's
// markup and the first render agree and the shortcut is filled in just after.
function useApple(): boolean | null {
  return useSyncExternalStore(
    noSubscribe,
    () => {
      const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
      return isApple(nav.userAgentData?.platform || nav.platform || nav.userAgent);
    },
    () => null,
  );
}
const noSubscribe = () => () => {};

export function Search({ sections }: { sections: readonly Section[] }) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [SearchPanel, setPanel] = useState<typeof Panel | undefined>(() => loaded);
  const apple = useApple();

  const preload = () => {
    if (SearchPanel) return;
    loadPanel().then(
      (p) => setPanel(() => p),
      () => {}, // the stand-in stays; the next open tries again
    );
  };
  // What had focus as it opened, for focus to go back to on closing: the panel's field takes focus as it mounts, before
  // the dialog notes where focus came from.
  const opener = useRef<HTMLElement | null>(null);
  const noteOpener = () => {
    const el = document.activeElement;
    opener.current = el instanceof HTMLElement && el !== document.body ? el : null;
  };
  // Each opening starts from an empty box. It's cleared as the dialog opens, never as it closes, so its last results
  // stay put while it fades out.
  const onOpenChange = (next: boolean) => {
    if (next) {
      noteOpener();
      preload();
      setSearch("");
    }
    setOpen(next);
  };

  const isOpen = useRef(open);
  useEffect(() => {
    isOpen.current = open;
  }, [open]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey) {
        e.preventDefault();
        if (isOpen.current) return setOpen(false);
        noteOpener();
        loadPanel().then(
          (p) => setPanel(() => p),
          () => {},
        );
        setSearch("");
        setOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const mod = apple ? "⌘" : "Ctrl";
  const close = () => onOpenChange(false);
  return (
    <>
      {/* A field's width where there's room for one; on a phone, beside the menu, its icon alone. Named by its words,
          which a phone keeps for screen readers, so its name is what it shows; the shortcut is aria-keyshortcuts'. */}
      <Button
        variant="outline"
        aria-keyshortcuts={apple ? "Meta+K" : "Control+K"}
        className="size-9 text-muted-foreground sm:w-full sm:max-w-md sm:justify-between"
        onClick={() => onOpenChange(true)}
        onPointerEnter={preload}
        onFocus={preload}
      >
        <span className="flex items-center gap-2">
          <SearchIcon aria-hidden /> <span className="max-sm:sr-only">Search the docs…</span>
        </span>
        <KbdGroup aria-hidden className={cn("hidden sm:flex", apple === null && "invisible")}>
          <Kbd>{mod}</Kbd>
          <Kbd>K</Kbd>
        </KbdGroup>
      </Button>
      {/* A phone's is the whole screen; elsewhere a wide panel in the top third, its height fixed so it never jumps. */}
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent
          data-docs-search=""
          showCloseButton={false}
          finalFocus={opener}
          className="top-0 left-0 flex h-dvh max-w-none translate-0 flex-col gap-0 overflow-hidden rounded-none p-0 shadow-2xl sm:top-[12vh] sm:left-1/2 sm:h-[min(36rem,76vh)] sm:max-w-2xl sm:-translate-x-1/2 sm:rounded-xl"
        >
          <DialogTitle className="sr-only">Search the docs</DialogTitle>
          <DialogDescription className="sr-only">
            Type to search every page, heading and API operation. Use the arrow keys to move through the results and
            Enter to open one.
          </DialogDescription>
          {SearchPanel ? (
            <SearchPanel sections={sections} search={search} onSearchChange={setSearch} onClose={close} />
          ) : (
            <SearchStandIn search={search} onSearchChange={setSearch} onClose={close} />
          )}
          <SearchFooter mod={mod} />
        </DialogContent>
      </Dialog>
    </>
  );
}
