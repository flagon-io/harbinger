import type { ReactNode } from "react";

import { cn } from "@harbinger/ui/lib/utils";

// The page's three columns: its section's pages at the left from md up, the page in the middle, and what's on it at the
// right from xl up. Both side columns keep their width when they have nothing to show (a page without headings, the
// reference, the home page), so the middle column sits in exactly the same place, at the same width, on every page.
// A page with no sidebar at all (`rail` left out) reserves its left column only where the right one shows too, so its
// middle stays centered on a tablet instead of sitting beside an empty column. A full page (`full`) has no right
// column: its middle takes the room, for what needs it, such as the email gallery's list beside its preview.
export function Columns({
  rail,
  toc,
  full = false,
  className,
  children,
}: {
  rail?: ReactNode;
  toc?: ReactNode;
  /** leave out the right column, for a page that needs its room */
  full?: boolean;
  /** the middle column's own spacing */
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className="mx-auto flex w-full max-w-page flex-1 gap-10 px-4 md:px-6">
      <aside
        className={cn(
          "sticky top-[calc(var(--header-row)+var(--tabs-row))] hidden max-h-[calc(100svh-var(--header-row)-var(--tabs-row))] w-rail shrink-0 overflow-y-auto py-8",
          rail === undefined ? "xl:block" : "md:block",
        )}
      >
        {rail}
      </aside>
      <main id="content" className={cn("min-w-0 flex-1", className)}>
        {children}
      </main>
      {!full && (
        <aside className="sticky top-[calc(var(--header-row)+var(--tabs-row))] hidden h-fit w-toc shrink-0 py-8 xl:block">
          {toc}
        </aside>
      )}
    </div>
  );
}
