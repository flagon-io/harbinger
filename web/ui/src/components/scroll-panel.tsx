"use client";

import type { ComponentProps } from "react";

import { ScrollArea } from "@harbinger/ui/components/ui/scroll-area";
import { cn } from "@harbinger/ui/lib/utils";

// A panel of a page that scrolls on its own: a sidebar, a table of contents, a menu's list, search's results. shadcn's
// Scroll Area, with its scrollbar in the theme's colors (globals.css), set up for a panel rather than a fixed box: it
// grows with what's in it up to the height its className caps it at (max-h-*), or fills a flex column (flex-1
// min-h-0), and only then scrolls. A column, so its viewport shrinks to that height. A scroll that reaches its end
// stops there, never carrying on to the page behind it.
export function ScrollPanel({
  className,
  ...props
}: Omit<ComponentProps<typeof ScrollArea>, "className"> & {
  className?: string;
}) {
  return (
    <ScrollArea
      className={cn("flex flex-col *:data-[slot=scroll-area-viewport]:overscroll-contain", className)}
      {...props}
    />
  );
}
