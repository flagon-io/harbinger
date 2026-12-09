"use client";

import { useEffect, useRef, useState, type ComponentProps, type RefObject } from "react";

// A code block or table wider than the page scrolls sideways, and what's past the edge has to be reachable without a
// mouse: while it overflows, it's a labeled region that takes focus, so the arrow keys scroll it. One that fits
// isn't, since a tab stop on everything that fits costs keyboard users more than it helps. Rendered as a region, so
// it scrolls by keyboard without JavaScript too; once the page runs, it's measured, and again whenever it resizes.
function useOverflows(ref: RefObject<HTMLElement | null>): boolean {
  const [overflows, setOverflows] = useState(true);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollWidth > el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    if (el.firstElementChild) observer.observe(el.firstElementChild);
    return () => observer.disconnect();
  }, [ref]);
  return overflows;
}

function region(overflows: boolean, label: string) {
  return overflows ? { tabIndex: 0, role: "region", "aria-label": label } : { tabIndex: undefined };
}

/** A code block: the pre itself scrolls (.prose-docs). */
export function ScrollingPre(props: ComponentProps<"pre">) {
  const ref = useRef<HTMLPreElement>(null);
  return <pre {...props} ref={ref} {...region(useOverflows(ref), "Code")} />;
}

/** A table, in a box that scrolls: the table keeps its own role, so the region is around it, never on it. */
export function ScrollingTable(props: ComponentProps<"table">) {
  const ref = useRef<HTMLDivElement>(null);
  return (
    <div ref={ref} className="overflow-x-auto" {...region(useOverflows(ref), "Table")}>
      <table {...props} />
    </div>
  );
}

/** A figure. A diagram's (lib/remark-repo-diagrams.ts) is in a box that scrolls once the page is too narrow to read it
 * whole, with a line under it saying so, which the page's stylesheet shows only then (app/global.css). */
export function ScrollingFigure({ className, children, ...props }: ComponentProps<"figure">) {
  const ref = useRef<HTMLDivElement>(null);
  const overflows = useOverflows(ref);
  if (!className?.split(" ").includes("diagram")) {
    return (
      <figure className={className} {...props}>
        {children}
      </figure>
    );
  }
  return (
    <figure className={className} {...props}>
      <div ref={ref} data-slot="diagram-scroll" {...region(overflows, "Diagram")}>
        {children}
      </div>
      <p data-slot="diagram-hint" aria-hidden="true">
        Scroll sideways to see all of it.
      </p>
    </figure>
  );
}
