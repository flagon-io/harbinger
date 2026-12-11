"use client";

import { ArrowDownIcon, ArrowUpIcon, CornerDownLeftIcon, SearchIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { DialogContent } from "@harbinger/ui/components/ui/dialog";
import { InputGroup, InputGroupAddon } from "@harbinger/ui/components/ui/input-group";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { cn } from "@harbinger/ui/lib/utils";

// A search dialog's frame: the docs' search and the product's command palette are both one. shadcn's CommandDialog's
// panel, from the top third down: the search box's row, the results, and the keys below. What's inside the results is
// search-command.tsx's, kept apart so a page can ship this, which is small, and load that, with cmdk, only once it's
// wanted; until then SearchStandIn holds its place. What it searches, and what choosing a row does, are the caller's:
// this is only how it looks, so every search looks the same.

/**
 * The dialog's panel, as shadcn's CommandDialog draws it, a column so the keys sit under the results: put it in a
 * Dialog, with a DialogTitle and a DialogDescription, which can be sr-only.
 */
export function SearchDialogContent({ className, ...props }: ComponentProps<typeof DialogContent>) {
  return (
    <DialogContent
      data-search-dialog=""
      showCloseButton={false}
      className={cn("top-1/3 flex translate-y-0 flex-col gap-0 overflow-hidden rounded-xl! p-0", className)}
      {...props}
    />
  );
}

/** The row the search box sits in: the box, then Cancel on a phone, which has no Escape, and Esc's hint elsewhere. */
export function SearchRow({ onClose, children }: { onClose: () => void; children: ReactNode }) {
  return (
    <div className="flex items-center gap-2 pe-2">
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
 * What the dialog shows while what's inside it loads, the first time it opens: a box like SearchInput (shadcn's
 * CommandInput), drawn without a command list, that takes what's typed (the panel picks it up), and the results'
 * skeleton.
 */
export function SearchStandIn({
  value,
  onValueChange,
  placeholder,
  label,
  maxLength,
  loading = "Loading search…",
  onClose,
}: {
  value: string;
  onValueChange: (value: string) => void;
  placeholder: string;
  /** The box's name, as SearchInput's aria-label is. */
  label: string;
  maxLength?: number;
  /** What a screen reader is told while it loads. */
  loading?: string;
  onClose: () => void;
}) {
  return (
    <div className="flex flex-col p-1">
      <SearchRow onClose={onClose}>
        {/* The same box as the command list's, drawn without it: its frame, height, icon and type. */}
        <div className="p-1 pb-0">
          <InputGroup className="border-input/30 bg-input/30 h-8 rounded-lg shadow-none *:data-[slot=input-group-addon]:pl-2">
            <input
              value={value}
              maxLength={maxLength}
              onChange={(e) => onValueChange(e.target.value)}
              placeholder={placeholder}
              aria-label={label}
              className="placeholder:text-muted-foreground w-full min-w-0 bg-transparent text-base outline-hidden sm:text-sm"
            />
            <InputGroupAddon>
              <SearchIcon className="size-4 shrink-0 opacity-50" aria-hidden />
            </InputGroupAddon>
          </InputGroup>
        </div>
      </SearchRow>
      <div className="max-h-72 overflow-hidden">
        <SearchResultsSkeleton label={loading} />
      </div>
    </div>
  );
}

/**
 * The keys, below the results, on screens that have a keyboard. mod, ⌘ or Ctrl as the platform has it, adds the hint
 * for opening a row in a new tab, for a dialog that can.
 */
export function SearchFooter({ mod }: { mod?: string }) {
  return (
    <footer className="text-muted-foreground hidden items-center gap-4 border-t px-4 py-2.5 text-xs sm:flex">
      <Hint keys={[<ArrowUpIcon key="up" aria-label="Up" />, <ArrowDownIcon key="down" aria-label="Down" />]}>
        to move
      </Hint>
      <Hint keys={[<CornerDownLeftIcon key="enter" aria-label="Enter" />]}>to open</Hint>
      <Hint keys={["Esc"]}>to close</Hint>
      {mod && (
        <span className="ms-auto">
          <Hint keys={[mod, <CornerDownLeftIcon key="enter" aria-label="Enter" />]}>in a new tab</Hint>
        </span>
      )}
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

const widths = [
  ["w-2/5", "w-4/5", "w-1/4"],
  ["w-1/3", "w-3/4", "w-1/3"],
  ["w-1/2", "w-2/3", "w-1/4"],
  ["w-1/4", "w-3/5", "w-1/5"],
  ["w-2/5", "w-4/5", "w-1/3"],
];

/**
 * Rows the shape of a result's under a group's heading, while results, or what's inside the dialog, are on their
 * way: the list keeps its layout, and never says nothing matches before it knows.
 */
export function SearchResultsSkeleton({ label = "Searching…" }: { label?: string }) {
  return (
    <div className="p-1">
      <span role="status" className="sr-only">
        {label}
      </span>
      <Skeleton aria-hidden className="m-2 h-3 w-24" />
      {widths.map(([title, snippet, crumbs], i) => (
        <div key={i} aria-hidden className="flex items-start gap-3 px-2.5 py-2">
          <Skeleton className="size-8 shrink-0" />
          <div className="flex min-w-0 flex-1 flex-col gap-1.5 pt-0.5">
            <Skeleton className={cn("h-3.5", title)} />
            <Skeleton className={cn("h-3", snippet)} />
            <Skeleton className={cn("h-3", crumbs)} />
          </div>
        </div>
      ))}
    </div>
  );
}
