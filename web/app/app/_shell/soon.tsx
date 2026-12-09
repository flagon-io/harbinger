"use client";

import type { LucideIcon } from "lucide-react";

import { SidebarMenuButton, SidebarMenuItem } from "@harbinger/ui/components/ui/sidebar";

import { SoonBadge } from "@/app/_shell/soon-badge";

// A sidebar's row for a page that isn't built: its icon and name, dimmed, and Soon. Not a link and not focusable, so
// it goes nowhere, and a screen reader reads it in the list as "<name>, coming soon". It keeps the pointer (no
// aria-disabled, whose pointer-events-none would also stop its tooltip), so collapsed to its icon it still says what
// it is and that it's coming, when hovered. Thumb-sized on a phone's sheet, as the sidebars' links are.
export function SoonItem({ label, icon: Icon }: { label: string; icon: LucideIcon }) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        data-soon=""
        tooltip={`${label}, coming soon`}
        className="cursor-default text-muted-foreground select-none hover:bg-transparent hover:text-muted-foreground active:bg-transparent active:text-muted-foreground max-md:h-11"
        render={<span />}
      >
        <Icon />
        <span className="min-w-0 flex-1 truncate">
          {label}
          <span className="sr-only">, coming soon</span>
        </span>
        <SoonBadge className="group-data-[collapsible=icon]:hidden" />
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}
