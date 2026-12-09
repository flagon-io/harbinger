import { cn } from "@harbinger/ui/lib/utils";

import { fillerClasses, type Columns } from "@/lib/grid";

/**
 * The cells a ruled grid's last row leaves empty, filled with one quiet cell, so every card keeps its one-column width
 * and the rule lines don't show through. With children it's an invitation; without, it's blank and hidden from
 * assistive technology. Hidden wherever the row is full, and always on phones.
 */
export function GridFiller({
  count,
  columns,
  children,
}: {
  count: number;
  columns: Columns;
  children?: React.ReactNode;
}) {
  return (
    <li aria-hidden={children ? undefined : true} className={cn(fillerClasses(count, columns), "bg-background p-2")}>
      {children && (
        <div className="flex w-full flex-col justify-center gap-1 rounded-lg border border-dashed bg-muted/40 p-4 text-sm text-pretty text-muted-foreground">
          {children}
        </div>
      )}
    </li>
  );
}
