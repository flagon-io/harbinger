import type { ReactNode } from "react";

import { Item, ItemActions, ItemContent, ItemMedia } from "@harbinger/ui/components/ui/item";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// The top of a settings page: its title and a line on what it's for, over a rule. The settings layout gives the
// column; the page gives the rest, starting with this.
export function SettingsHeader({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <header className="mb-8 flex flex-col gap-2 border-b pb-6">
      <h1 className="font-display text-3xl wrap-break-word">{title}</h1>
      {children && <div className="text-pretty text-muted-foreground">{children}</div>}
    </header>
  );
}

// The skeletons draw a page's shapes at their sizes, so nothing moves when it arrives: the title's text-3xl line is
// h-9, a line of the description's text-base h-6; a section's heading (text-base) h-6 and its line (text-sm) h-5.

/** A settings page while it loads: its header's shape (lines of description), then whatever the page has. */
export function SettingsSkeleton({ lines = 1, children }: { lines?: number; children?: ReactNode }) {
  return (
    <div aria-busy className="flex flex-col">
      <span className="sr-only">Loading…</span>
      <div aria-hidden className="mb-8 flex flex-col gap-2 border-b pb-6">
        <Skeleton className="h-9 w-64 max-w-full" />
        {Array.from({ length: lines }, (_, i) => (
          <div key={i} className="flex h-6 items-center">
            <Skeleton className={i === lines - 1 ? "h-4 w-2/3" : "h-4 w-full"} />
          </div>
        ))}
      </div>
      <div aria-hidden className="flex flex-col gap-10">
        {children}
      </div>
    </div>
  );
}

/** A section while it loads: its heading and line, a button at the right if it has one, and its list's rows. */
export function SectionSkeleton({ rows = 2, action = false }: { rows?: number; action?: boolean }) {
  return (
    <div className="flex flex-col gap-4">
      <SectionHeadingSkeleton action={action} />
      <ul className="flex flex-col rounded-lg border">
        {Array.from({ length: rows }, (_, i) => (
          <ListRowSkeleton key={i} />
        ))}
      </ul>
    </div>
  );
}

/** A section of facts while it loads (a session's, a token's; a token's scopes): its heading, line and button, then the rows. */
export function FactsSkeleton({ facts, action = true }: { facts: number; action?: boolean }) {
  return (
    <div className="flex flex-col gap-4">
      <SectionHeadingSkeleton action={action} />
      <div className="flex flex-col rounded-lg border">
        {Array.from({ length: facts }, (_, i) => (
          <div key={i} className="flex flex-col gap-1 border-b px-4 py-3 last:border-b-0 sm:flex-row sm:gap-4">
            <div className="flex h-5 items-center sm:w-48 sm:shrink-0">
              <Skeleton className="h-3.5 w-28" />
            </div>
            <div className="flex h-5 items-center">
              <Skeleton className="h-3.5 w-44" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export function SectionHeadingSkeleton({ action }: { action: boolean }) {
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex flex-col gap-1">
        <div className="flex h-6 items-center">
          <Skeleton className="h-4 w-48" />
        </div>
        <div className="flex h-5 items-center">
          <Skeleton className="h-3.5 w-80 max-w-full" />
        </div>
      </div>
      {action && <Skeleton className="h-8 w-40" />}
    </div>
  );
}

// A row of a settings list (ListRow) while it loads, drawn with the same Item, so it's the row's height: the title's
// line (a badge's h-5) and the description's (text-sm, leading-normal: 21px).
function ListRowSkeleton() {
  return (
    <Item render={<li />} className="rounded-none border-b-border last:border-b-transparent">
      <ItemMedia variant="icon" className="hidden sm:flex">
        <Skeleton className="size-4" />
      </ItemMedia>
      <ItemContent>
        <div className="flex h-5 items-center">
          <Skeleton className="h-3.5 w-48 max-w-full" />
        </div>
        <div className="flex h-5.25 items-center">
          <Skeleton className="h-3.5 w-64 max-w-full" />
        </div>
      </ItemContent>
      <ItemActions>
        <Skeleton className="h-8 w-20" />
      </ItemActions>
    </Item>
  );
}
