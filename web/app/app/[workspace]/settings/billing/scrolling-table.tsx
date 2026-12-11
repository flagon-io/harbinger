"use client";

import { type ComponentProps, useEffect, useRef, useState } from "react";

import { Table } from "@harbinger/ui/components/ui/table";

// A table that may be wider than a phone: shadcn's Table, in shadcn's bordered box, as its data tables are. Table
// scrolls sideways in a container that takes no focus, so what's past the edge couldn't be reached by keyboard; here
// the box scrolls instead (Table's own container lets the table overflow into it), and while it overflows it's a
// labeled region taking focus, so the arrow keys scroll it; one that fits isn't a tab stop. A region from the start,
// so it scrolls by keyboard before the page runs; measured once it does, and again whenever it resizes.
export function ScrollingTable({ label, ...props }: ComponentProps<typeof Table> & { label: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [overflows, setOverflows] = useState(true);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollWidth > el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    const table = el.querySelector("table");
    if (table) observer.observe(table);
    return () => observer.disconnect();
  }, []);
  return (
    <div
      ref={ref}
      className="overflow-x-auto rounded-md border *:data-[slot=table-container]:overflow-visible"
      {...(overflows ? { tabIndex: 0, role: "region", "aria-label": label } : {})}
    >
      <Table {...props} />
    </div>
  );
}
