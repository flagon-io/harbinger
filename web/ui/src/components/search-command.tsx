"use client";

import { CornerDownLeftIcon, type LucideIcon, SearchXIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

import { ScrollPanel } from "@harbinger/ui/components/scroll-panel";
import { Command, CommandInput, CommandItem, CommandList, CommandShortcut } from "@harbinger/ui/components/ui/command";
import { cn } from "@harbinger/ui/lib/utils";

// What's inside a search dialog (search-dialog.tsx): shadcn's Command, laid out as the docs' search and the product's
// command palette both have it. A search box spanning the dialog, then the results, grouped under CommandGroup's
// headings, each row an icon's tile, a title and a line saying what it is, with Enter's hint on the selected one. Kept
// apart from the frame, so a page can ship the dialog and load this, and cmdk with it, only once it's wanted.

/** shadcn's Command, filling the panel above the footer, its own frame and padding taken off. */
export function SearchCommand({ className, ...props }: ComponentProps<typeof Command>) {
  return <Command className={cn("min-h-0 flex-1 rounded-none! bg-transparent p-0", className)} {...props} />;
}

/**
 * The search box: shadcn's CommandInput, in a SearchRow, drawn flush by globals.css. At a phone's type size there, so
 * it never zooms, and the body's elsewhere.
 */
export function SearchInput({ className, ...props }: ComponentProps<typeof CommandInput>) {
  return <CommandInput className={cn("text-base sm:text-sm", className)} {...props} />;
}

/**
 * The results: shadcn's CommandList, as tall as what's in it, in a panel that scrolls with the design system's
 * scrollbar. The row the arrow keys move to is scrolled into view, clear of the panel's edge. dimmed fades what's
 * shown while what replaces it is on its way.
 */
export function SearchList({
  className,
  dimmed = false,
  ...props
}: ComponentProps<typeof CommandList> & { dimmed?: boolean }) {
  return (
    <ScrollPanel className="min-h-0 flex-1 *:data-[slot=scroll-area-viewport]:scroll-py-2">
      <CommandList
        className={cn("max-h-none overflow-visible p-2 transition-opacity", dimmed && "opacity-60", className)}
        {...props}
      />
    </ScrollPanel>
  );
}

/** A kind's icon, in a tile, at the start of a row. */
export function SearchIconTile({ icon: Icon }: { icon: LucideIcon }) {
  return (
    <span className="bg-background text-muted-foreground flex size-8 shrink-0 items-center justify-center rounded-md border shadow-xs">
      <Icon className="size-4" aria-hidden />
    </span>
  );
}

/** Enter's hint, at the end of the selected row. */
export function SearchOpenHint() {
  return (
    <CommandShortcut aria-hidden className="self-center opacity-0 group-data-selected/command-item:opacity-100">
      <CornerDownLeftIcon className="size-3.5" />
    </CommandShortcut>
  );
}

/**
 * A row: its icon's tile, then what's in it (a SearchItemTitle, and a SearchItemDescription or more lines), then
 * Enter's hint while it's selected. hint={false} leaves the hint off, for a row that can't be chosen.
 */
export function SearchItem({
  icon,
  hint = true,
  className,
  children,
  ...props
}: ComponentProps<typeof CommandItem> & { icon: LucideIcon; hint?: boolean }) {
  return (
    <CommandItem className={cn("items-start gap-3 px-2.5 py-2 max-sm:min-h-11", className)} {...props}>
      <SearchIconTile icon={icon} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">{children}</span>
      {hint && <SearchOpenHint />}
    </CommandItem>
  );
}

/** A row's title, on one line. */
export function SearchItemTitle({ className, ...props }: ComponentProps<"span">) {
  return <span className={cn("text-foreground truncate font-medium", className)} {...props} />;
}

/** What a row is, in a line under its title. */
export function SearchItemDescription({ className, ...props }: ComponentProps<"span">) {
  return <span className={cn("text-muted-foreground truncate text-xs", className)} {...props} />;
}

/**
 * What the list says when nothing matches, or search can't be had: an icon, what happened, and what to try. A status,
 * read out as it appears, unless announce is false, for a list that says what it holds another way.
 */
export function SearchEmpty({
  title,
  announce = true,
  children,
}: {
  title: ReactNode;
  announce?: boolean;
  children?: ReactNode;
}) {
  return (
    <div role={announce ? "status" : undefined} className="flex flex-col items-center px-6 pt-8 pb-6 text-center">
      <div className="bg-muted mb-3 flex size-10 items-center justify-center rounded-full">
        <SearchXIcon aria-hidden className="text-muted-foreground size-5" />
      </div>
      <p className="text-foreground font-medium">{title}</p>
      {children && <p className="text-muted-foreground mt-1 max-w-sm text-sm">{children}</p>}
    </div>
  );
}
