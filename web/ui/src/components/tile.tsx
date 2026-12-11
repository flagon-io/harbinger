import type { ComponentProps } from "react";

import { cn } from "@harbinger/ui/lib/utils";

/** A tile's colors: the brand's color with its foreground on it, or, quieter, the brand's text on its tint. */
export type TileTone = "brand" | "tint";

const sizes = {
  sm: "size-6 rounded-md text-xs",
  default: "size-8 rounded-lg text-base",
  lg: "size-12 rounded-xl text-xl",
};

/**
 * A tile: a letter or an icon on a field of its own color, standing for something that has no picture of its own yet,
 * such as a workspace. Its two colors are one thing, never the row's it sits in: globals.css sets them together, outside
 * any layer (tile-colors), so a menu item, a select's option or a command's row that recolors everything inside it
 * while highlighted can't turn its letter the accent's. Decorative beside a name, so hide it then (aria-hidden).
 */
export function Tile({
  tone = "brand",
  size = "default",
  className,
  ...props
}: ComponentProps<"span"> & { tone?: TileTone; size?: keyof typeof sizes }) {
  return (
    <span
      data-slot="tile"
      data-tile={tone}
      className={cn(
        "flex shrink-0 items-center justify-center font-semibold tracking-tight select-none",
        sizes[size],
        className,
      )}
      {...props}
    />
  );
}
