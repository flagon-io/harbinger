"use client";

import type { ReactNode } from "react";

import { ScrollPanel } from "@harbinger/ui/components/scroll-panel";
import { SidebarContent } from "@harbinger/ui/components/ui/sidebar";

// A sidebar's pages, between its header and its foot (shadcn's SidebarContent), scrolling in a Scroll Area when
// they're taller than the window, with the design system's scrollbar rather than the system's. shadcn's scrolls
// natively, so ours turns that off and scrolls inside it instead; what's in it is the same column of groups, filling
// the height, so a group with mt-auto still sits at the foot. Collapsed to its icons, its scrollbar hides, as shadcn's
// own overflow does.
export function SidebarScroll({ children }: { children: ReactNode }) {
  return (
    <SidebarContent className="overflow-hidden">
      <ScrollPanel className="min-h-0 flex-1 group-data-[collapsible=icon]:*:data-[slot=scroll-area-scrollbar]:hidden">
        <div className="flex min-h-full flex-col gap-2">{children}</div>
      </ScrollPanel>
    </SidebarContent>
  );
}
