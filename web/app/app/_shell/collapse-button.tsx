"use client";

import { PanelLeftCloseIcon, PanelLeftOpenIcon } from "lucide-react";

import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from "@harbinger/ui/components/ui/sidebar";

// Collapsing a sidebar, at its foot, the same in a workspace's, your settings' and a workspace's settings': the
// button's icon sits in the sidebar's icon column, so it stays exactly where it was whether the sidebar is open or
// collapsed, and never moves with the page's header. A desktop's only: on a phone the sidebar is a sheet, opened from
// the header and closed beside its top row.
export function CollapseButton() {
  const { open, toggleSidebar, isMobile } = useSidebar();
  if (isMobile) {
    return null;
  }
  const label = open ? "Collapse sidebar" : "Expand sidebar";
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton tooltip={label} aria-expanded={open} onClick={toggleSidebar}>
          {open ? <PanelLeftCloseIcon /> : <PanelLeftOpenIcon />}
          <span>{label}</span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
