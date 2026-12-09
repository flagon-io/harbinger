"use client";

import { FileTextIcon, HomeIcon } from "lucide-react";

import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
} from "@harbinger/ui/components/ui/sidebar";

// The product's: the page sits in a rounded panel beside the sidebar.
export default function SidebarVariantInset() {
  return (
    <SidebarProvider
      className="relative h-56 min-h-0 overflow-hidden rounded-lg border"
      style={{ "--sidebar-width": "10rem" } as React.CSSProperties}
    >
      <Sidebar variant="inset" className="absolute h-full">
        <SidebarContent>
          <SidebarGroup>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton isActive>
                  <HomeIcon />
                  <span>Home</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
              <SidebarMenuItem>
                <SidebarMenuButton>
                  <FileTextIcon />
                  <span>Records</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroup>
        </SidebarContent>
      </Sidebar>
      <SidebarInset />
    </SidebarProvider>
  );
}
