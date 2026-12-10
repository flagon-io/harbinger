"use client";

import { createContext, type ReactNode, type RefObject, useContext, useEffect, useMemo, useRef, useState } from "react";

import { isPaletteShortcut } from "@/lib/palette";

// What the workspace's frame shares between the command palette, the Ask panel and the overview's field
// (docs/engineering/assistant.md#the-command-palette): whether each is open, what the palette opens with, what had
// focus as it opened, and a question on its way from the palette to the panel. It's the frame's
// ([workspace]/layout.tsx), so ⌘K or Ctrl K opens the palette from any of the workspace's pages, its settings'
// included, even before the palette's own part has streamed in: it opens as soon as it has.

/** A question asked from the palette: the panel sends it as the first message of a new conversation. */
export type AskRequest = { id: number; text: string };

/**
 * What the palette's box is to hold, and a count that changes each time it's set: an opening with an empty box, or with
 * what was typed into the overview's field, and each character typed there before the box had focus.
 */
export type Seed = { text: string; at: number };

type Commands = {
  paletteOpen: boolean;
  /** What the palette's box holds as it opens: what was typed into the overview's field to open it. */
  seed: Seed;
  /** What had focus as the palette opened, for focus to go back to as it closes. */
  opener: RefObject<HTMLElement | null>;
  /** Opens the palette with text in its box; once it's open, text goes on the end of what's there. */
  openPalette: (text?: string) => void;
  setPaletteOpen: (open: boolean) => void;
  askOpen: boolean;
  setAskOpen: (open: boolean) => void;
  /** The question for the panel to send, until it has. */
  askRequest: AskRequest | null;
  /** Closes the palette, and once it has, opens the panel with text as its question. */
  askFromPalette: (text: string) => void;
  /** Called as the palette finishes closing: the panel opens with the question waiting, if there is one. */
  paletteClosed: () => void;
  /** The panel has sent the question. */
  takeAskRequest: (id: number) => void;
};

const CommandsContext = createContext<Commands | null>(null);

/** The frame's commands. Outside a workspace's frame there are none, and this throws. */
export function useCommands(): Commands {
  const commands = useContext(CommandsContext);
  if (!commands) {
    throw new Error("useCommands is for the workspace's frame, under CommandsProvider");
  }
  return commands;
}

// A modal dialog other than the palette is open (a sheet, a confirmation): ⌘K leaves it be rather than fight it for
// focus.
const otherDialogOpen = () =>
  document.querySelector(
    ":is([data-slot=dialog-content], [data-slot=sheet-content], [data-slot=alert-dialog-content])" +
      "[data-open]:not([data-command-palette])",
  ) !== null;

export function CommandsProvider({ children }: { children: ReactNode }) {
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [seed, setSeed] = useState<Seed>({ text: "", at: 0 });
  const [askOpen, setAskOpen] = useState(false);
  const [askRequest, setAskRequest] = useState<AskRequest | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const pending = useRef<string | null>(null);
  const nextId = useRef(1);
  const isOpen = useRef(paletteOpen);
  useEffect(() => {
    isOpen.current = paletteOpen;
  }, [paletteOpen]);

  const value = useMemo<Commands>(() => {
    const noteOpener = () => {
      const el = document.activeElement;
      opener.current = el instanceof HTMLElement && el !== document.body ? el : null;
    };
    return {
      paletteOpen,
      seed,
      opener,
      openPalette: (text = "") => {
        if (isOpen.current) {
          setSeed((s) => ({ text: s.text + text, at: s.at + 1 }));
          return;
        }
        noteOpener();
        setSeed((s) => ({ text, at: s.at + 1 }));
        setPaletteOpen(true);
      },
      setPaletteOpen: (open) => {
        if (open) {
          noteOpener();
          setSeed((s) => ({ text: "", at: s.at + 1 }));
        }
        setPaletteOpen(open);
      },
      askOpen,
      // Closing the panel drops a question it hadn't sent yet: it's never sent the next time it opens.
      setAskOpen: (open) => {
        if (!open) {
          setAskRequest(null);
        }
        setAskOpen(open);
      },
      askRequest,
      askFromPalette: (text) => {
        pending.current = text;
        setPaletteOpen(false);
      },
      paletteClosed: () => {
        const text = pending.current;
        pending.current = null;
        if (text !== null) {
          setAskRequest({ id: nextId.current++, text });
          setAskOpen(true);
        }
      },
      takeAskRequest: (id) => setAskRequest((r) => (r?.id === id ? null : r)),
    };
  }, [paletteOpen, seed, askOpen, askRequest]);

  // ⌘K on Apple's platforms, Ctrl K elsewhere (either works on both), from anywhere on the page: opens the palette,
  // or closes it if it's open.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!isPaletteShortcut(e) || e.isComposing) {
        return;
      }
      if (isOpen.current) {
        e.preventDefault();
        setPaletteOpen(false);
        return;
      }
      if (otherDialogOpen()) {
        return;
      }
      e.preventDefault();
      const el = document.activeElement;
      opener.current = el instanceof HTMLElement && el !== document.body ? el : null;
      setSeed((s) => ({ text: "", at: s.at + 1 }));
      setPaletteOpen(true);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return <CommandsContext value={value}>{children}</CommandsContext>;
}
