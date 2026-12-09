import { ArrowDownIcon, ArrowUpIcon, CornerDownLeftIcon, SearchIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { cn } from "@harbinger/ui/lib/utils";

// The search dialog's frame, shared by the panel (search-panel.tsx, loaded the first time the dialog opens) and the
// stand-in shown while it loads, so the two line up and nothing moves when one replaces the other. Small, and free of
// what the panel brings (the command list, the result shaping, the recents), since every page ships it.

export const placeholder = "Search the docs…";

/** The row the search box sits in: the box, then Cancel on a phone and Esc's hint elsewhere. */
export function SearchRow({ onClose, children }: { onClose: () => void; children: ReactNode }) {
  return (
    <div className="flex items-center gap-2 border-b pe-3 sm:pe-4">
      <div className="min-w-0 flex-1">{children}</div>
      <Button variant="ghost" size="sm" className="sm:hidden" onClick={onClose}>
        Cancel
      </Button>
      <Kbd className="hidden sm:inline-flex">Esc</Kbd>
    </div>
  );
}

/**
 * What the dialog shows while its panel loads, the first time it opens: a search box that takes what's typed (the
 * panel picks it up), and the results' skeleton.
 */
export function SearchStandIn({
  search,
  onSearchChange,
  onClose,
}: {
  search: string;
  onSearchChange: (search: string) => void;
  onClose: () => void;
}) {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <SearchRow onClose={onClose}>
        {/* The same box as the command list's, drawn without it: its height, padding, icon and type. */}
        <div className="flex h-14 items-center gap-2 ps-4">
          <SearchIcon className="size-4 shrink-0 opacity-50" aria-hidden />
          <input
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={placeholder}
            aria-label="Search the docs"
            className="w-full min-w-0 bg-transparent text-base outline-hidden placeholder:text-muted-foreground sm:text-sm"
          />
        </div>
      </SearchRow>
      <div className="min-h-0 flex-1 overflow-hidden p-2">
        <ResultsSkeleton label="Loading search…" />
      </div>
    </div>
  );
}

/** The keys, below the results, on screens that have a keyboard. */
export function SearchFooter({ mod }: { mod: string }) {
  return (
    <footer className="hidden items-center gap-4 border-t px-4 py-2.5 text-xs text-muted-foreground sm:flex">
      <Hint keys={[<ArrowUpIcon key="up" aria-label="Up" />, <ArrowDownIcon key="down" aria-label="Down" />]}>
        to move
      </Hint>
      <Hint keys={[<CornerDownLeftIcon key="enter" aria-label="Enter" />]}>to open</Hint>
      <Hint keys={["Esc"]}>to close</Hint>
      <span className="ms-auto">
        <Hint keys={[mod, <CornerDownLeftIcon key="enter" aria-label="Enter" />]}>in a new tab</Hint>
      </span>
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
 * Rows the shape of a hit's (its icon, title, snippet and breadcrumb) under a group's heading, while results, or the
 * panel itself, are on their way: the list keeps its layout, and never says nothing matches before it knows.
 */
export function ResultsSkeleton({ label = "Searching…" }: { label?: string }) {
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
