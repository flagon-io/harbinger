import type { ReactNode } from "react";

import { ScrollPanel } from "@harbinger/ui/components/scroll-panel";
import { cn } from "@harbinger/ui/lib/utils";

// The page's three columns: its section's pages at the left from md up, the page in the middle, and what's on it at the
// right from xl up. Both side columns keep their width when they have nothing to show (a page without headings, the
// reference, the home page), so the middle column sits in exactly the same place, at the same width, on every page.
// A page with no sidebar at all (`rail` left out) reserves its left column only where the right one shows too, so its
// middle stays centered on a tablet instead of sitting beside an empty column. A full page (`full`) has no right
// column: its middle takes the room, for what needs it, such as the email gallery's list beside its preview.
//
// The frame and the left column are the docs' layout's (app/(docs)/layout.tsx), so the sidebar stays put, scrolled
// where it was, as you go from page to page; the middle and the right are each page's (Content).

// Each side column stays in view under the header as the page scrolls, and scrolls on its own when it's taller than
// the window less the footer: a sticky column stops at the end of the row it's in, which ends at the footer, so one
// as tall as the window under the header would be pushed up under the header at the end of a page.
const side = "sticky top-[calc(var(--header-row)+var(--tabs-row))] hidden h-fit shrink-0";
const tall = "max-h-[calc(100svh-var(--header-row)-var(--tabs-row)-var(--footer-row))]";

/** The row the columns sit in, with the left column. */
export function Frame({ rail, children }: { rail?: ReactNode; children: ReactNode }) {
  return (
    <div className="mx-auto flex w-full max-w-page flex-1 gap-10 px-4 md:px-6">
      <aside className={cn(side, "w-rail", rail === undefined ? "xl:block" : "md:block")}>{rail}</aside>
      {children}
    </div>
  );
}

/** A side column's list (the sidebar, the table of contents), scrolling within the window's height. */
export function SideScroll({ children }: { children: ReactNode }) {
  return (
    <ScrollPanel className={tall}>
      <div className="py-8 pe-3">{children}</div>
    </ScrollPanel>
  );
}

/** The middle column, and the right one with what's on the page. */
export function Content({
  toc,
  full = false,
  className,
  children,
}: {
  toc?: ReactNode;
  full?: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <>
      <main id="content" className={cn("min-w-0 flex-1", className)}>
        {children}
      </main>
      {!full && <aside className={cn(side, "w-toc xl:block")}>{toc}</aside>}
    </>
  );
}

/** All three, for a page outside the docs' sections (the home page). */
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
    <Frame rail={rail}>
      <Content toc={toc} full={full} className={className}>
        {children}
      </Content>
    </Frame>
  );
}
