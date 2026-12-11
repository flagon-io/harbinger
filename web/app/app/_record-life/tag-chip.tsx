import type { ReactNode } from "react";

import { tagSwatch } from "@/lib/tags";

// A tag as a chip: a dot in its color and its name, in the foreground's color, so it reads in either theme whatever
// its color. Anything after the name (a button to take it off) sits inside the chip, at its end.
export function TagChip({ name, color, children }: { name: string; color: string; children?: ReactNode }) {
  return (
    <span className="inline-flex h-7 max-w-full items-center gap-1.5 rounded-full border bg-background px-2.5 text-sm font-medium text-foreground has-[button]:pe-0.5">
      <span aria-hidden className={`size-2 shrink-0 rounded-full ${tagSwatch(color)}`} />
      <span className="min-w-0 truncate">{name}</span>
      {children}
    </span>
  );
}

// Tags on a record, read-only: a list of chips, named for a screen reader ("Tags on Avery Home"); nothing when there
// are none.
export function TagList({
  label,
  tags,
}: {
  label: string;
  tags: readonly { id: string; name: string; color: string }[];
}) {
  if (tags.length === 0) {
    return null;
  }
  return (
    <ul aria-label={label} className="flex flex-wrap items-center gap-1.5">
      {tags.map((t) => (
        <li key={t.id} className="min-w-0">
          <TagChip name={t.name} color={t.color} />
        </li>
      ))}
    </ul>
  );
}
