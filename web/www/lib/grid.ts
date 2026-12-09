// A grid whose last row runs short keeps every card one column wide, and fills the leftover cells with one filler
// spanning them. Which cells are left over depends on the breakpoint, so the filler's classes are worked out here,
// per breakpoint, from literal class names (Tailwind only generates classes it can find written out).

export type Breakpoint = "sm" | "md" | "lg" | "xl";

/** A grid's column count from each breakpoint up; below the first, it's one column. */
export type Columns = Partial<Record<Breakpoint, number>>;

const order: readonly Breakpoint[] = ["sm", "md", "lg", "xl"];

const show: Record<Breakpoint, string> = { sm: "sm:flex", md: "md:flex", lg: "lg:flex", xl: "xl:flex" };
const hide: Record<Breakpoint, string> = { sm: "sm:hidden", md: "md:hidden", lg: "lg:hidden", xl: "xl:hidden" };
const span: Record<Breakpoint, readonly string[]> = {
  sm: ["", "sm:col-span-1", "sm:col-span-2", "sm:col-span-3", "sm:col-span-4"],
  md: ["", "md:col-span-1", "md:col-span-2", "md:col-span-3", "md:col-span-4"],
  lg: ["", "lg:col-span-1", "lg:col-span-2", "lg:col-span-3", "lg:col-span-4"],
  xl: ["", "xl:col-span-1", "xl:col-span-2", "xl:col-span-3", "xl:col-span-4"],
};

/** How many cells a grid of count items in this many columns leaves empty in its last row. */
export function shortfall(count: number, columns: number): number {
  const rest = count % columns;
  return rest === 0 ? 0 : columns - rest;
}

/**
 * The classes for a grid's filler: hidden wherever the last row is full (always at one column, on phones), and
 * spanning exactly the empty cells wherever it isn't.
 */
export function fillerClasses(count: number, columns: Columns): string {
  const classes = ["hidden"];
  for (const bp of order) {
    const n = columns[bp];
    if (n === undefined) {
      continue;
    }
    if (n > 5) {
      throw new Error(`a grid of ${n} columns is wider than the filler supports`);
    }
    const empty = shortfall(count, n);
    classes.push(empty === 0 ? hide[bp] : `${show[bp]} ${span[bp][empty]}`);
  }
  return classes.join(" ");
}
