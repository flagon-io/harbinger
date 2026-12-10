"use client";

import { type ComponentProps, useEffect, useRef, useState } from "react";

// A table that may be wider than a phone: shadcn's Table scrolls sideways in a container that takes no focus, so
// what's past the edge couldn't be reached by keyboard. This is the table element with Table's own look, in a box
// that, while it overflows, is a labeled region taking focus, so the arrow keys scroll it; one that fits isn't a tab
// stop. A region from the start, so it scrolls by keyboard before the page runs; measured once it does, and again
// whenever it resizes.
export function ScrollingTable({ label, ...props }: ComponentProps<"table"> & { label: string }) {
  const ref = useRef<HTMLDivElement>(null);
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
  }, []);
  return (
    <div
      ref={ref}
      className="relative w-full overflow-x-auto rounded-lg border"
      {...(overflows ? { tabIndex: 0, role: "region", "aria-label": label } : {})}
    >
      <table data-slot="table" className="w-full caption-bottom text-sm" {...props} />
    </div>
  );
}
