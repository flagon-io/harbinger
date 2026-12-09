import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

// A settings list is one bordered <ul> of these: what the thing is (its icon, its title with badges for its state, a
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
  description: ReactNode;
  warning?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <Item render={<li />} className="rounded-none border-b-border last:border-b-transparent">
      <ItemMedia variant="icon" className="hidden text-muted-foreground sm:flex">
        {icon}
      </ItemMedia>
      <ItemContent className="min-w-0 basis-60 max-sm:basis-full">
        <ItemTitle className="line-clamp-none">
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">{title}</span>
        </ItemTitle>
        <ItemDescription className="line-clamp-none">{description}</ItemDescription>
        {warning}
      </ItemContent>
      {actions && <ItemActions className="flex-wrap empty:hidden">{actions}</ItemActions>}
    </Item>
  );
}

// A list's pages, by cursor, under it: back to the newest once you've gone on, and on to older ones while there are.
// The cursor travels in the page's address, so each page is drawn by the server and can be linked to.
export function Pager({ base, cursor, next }: { base: string; cursor?: string; next?: string }) {
  if (!cursor && !next) {
    return null;
  }
  return (
    <nav aria-label="Pages" className="flex justify-end gap-2">
      {cursor && (
        <Link href={base} className={buttonVariants({ variant: "outline", size: "sm" })}>
          <ChevronLeftIcon aria-hidden data-icon="inline-start" />
          Newest
        </Link>
      )}
      {next && (
        <Link
          href={`${base}?cursor=${encodeURIComponent(next)}`}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Older
          <ChevronRightIcon aria-hidden data-icon="inline-end" />
        </Link>
      )}
    </nav>
  );
}
