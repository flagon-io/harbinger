import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";

import { buttonVariants } from "./ui/button";
import { Item, ItemActions, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "./ui/item";

// A list is one bordered <ul> of these, wherever a page lists things (settings, the console, an app): what the thing is (its icon, its title with badges for its state, a
// line about it, and any warning under that), and its actions at the right; on a phone, always under it, so every row
// of a list is the same shape.
export function SettingsList({ label, children }: { label: string; children: ReactNode }) {
  return (
    <ul aria-label={label} className="flex flex-col rounded-lg border">
      {children}
    </ul>
  );
}

export function ListRow({
  icon,
  title,
  description,
  warning,
  actions,
}: {
  icon: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  warning?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <Item render={<li />} className="border-b-border rounded-none last:border-b-transparent">
      <ItemMedia variant="icon" className="text-muted-foreground hidden sm:flex">
        {icon}
      </ItemMedia>
      <ItemContent className="min-w-0 basis-60 max-sm:basis-full">
        <ItemTitle className="line-clamp-none">
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">{title}</span>
        </ItemTitle>
        {description != null && <ItemDescription className="line-clamp-none">{description}</ItemDescription>}
        {warning}
      </ItemContent>
      {actions && <ItemActions className="flex-wrap empty:hidden">{actions}</ItemActions>}
    </Item>
  );
}

// A list's pages, by cursor, under it: back to the newest once you've gone on, and on to older ones while there are.
// The cursor travels in the page's address, so each page is drawn by the server and can be linked to. A base with a
// query (a filter) keeps it; a list that isn't by date names its ends otherwise (first, more).
export function Pager({
  base,
  cursor,
  next,
  first = "Newest",
  more = "Older",
}: {
  base: string;
  cursor?: string;
  next?: string;
  first?: string;
  more?: string;
}) {
  if (!cursor && !next) {
    return null;
  }
  return (
    <nav aria-label="Pages" className="flex justify-end gap-2">
      {cursor && (
        <Link href={base} className={buttonVariants({ variant: "outline", size: "sm" })}>
          <ChevronLeftIcon aria-hidden data-icon="inline-start" />
          {first}
        </Link>
      )}
      {next && (
        <Link
          href={`${base}${base.includes("?") ? "&" : "?"}cursor=${encodeURIComponent(next)}`}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          {more}
          <ChevronRightIcon aria-hidden data-icon="inline-end" />
        </Link>
      )}
    </nav>
  );
}
