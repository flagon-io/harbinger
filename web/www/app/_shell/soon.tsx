"use client";

import type { LucideIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { SidebarMenuButton, SidebarMenuItem } from "@harbinger/ui/components/ui/sidebar";
import { cn } from "@harbinger/ui/lib/utils";

// Soon, on what's planned but not built: the design system's Badge, outlined in the border's color with the muted
// text's, so it reads in both themes without competing with what you can use. A screen reader hears "coming soon"
// from the row it's in (SoonItem), never the bare word, so the badge itself is hidden from it.
export function SoonBadge({ className }: { className?: string }) {
  return (
    <Badge aria-hidden variant="outline" className={cn("font-normal text-muted-foreground", className)}>
      Soon
    </Badge>
  );
}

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
