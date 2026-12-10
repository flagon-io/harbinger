"use client";

import type { ReactNode } from "react";

import { SidebarFooter } from "@harbinger/ui/components/ui/sidebar";

// A sidebar's foot (shadcn's SidebarFooter): the resources and the collapse button (and in your settings, the way into
// your workspaces), pinned under the pages
// as they scroll (SidebarScroll), with one line across the sidebar's whole width between them, so it's plain the foot
// stays put and the pages scroll behind it. Edge to edge: on a desktop the inset sidebar pads its panel, so the foot
// reaches through that padding to both edges and pads its own rows back to where they were; a phone's sheet has none.
export function SidebarFoot({ children }: { children: ReactNode }) {
  return (
    <SidebarFooter className="border-t border-sidebar-border group-data-[variant=inset]:-mx-2 group-data-[variant=inset]:px-4">
      {children}
    </SidebarFooter>
  );
}
