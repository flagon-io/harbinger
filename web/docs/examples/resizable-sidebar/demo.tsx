"use client";

import { FileTextIcon, HomeIcon, SettingsIcon, UsersIcon } from "lucide-react";

import { ResizableSidebarProvider, SidebarResizeHandle } from "@harbinger/ui/components/resizable-sidebar";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@harbinger/ui/components/ui/sidebar";

const pages = [
  { label: "Home", Icon: HomeIcon },
  { label: "Records", Icon: FileTextIcon },
  { label: "Members", Icon: UsersIcon },
  { label: "Settings", Icon: SettingsIcon },
];

// A workspace's frame with its edge to drag: wider, narrower, or past the narrowest to collapse it to its icons. A
// click on the edge collapses or opens it; a double-click puts the width back. In the product the layout passes the
// width from its cookie as defaultWidth; here it's bounded to the preview (the provider's height, and the sidebar
// absolute rather than fixed).
export default function ResizableSidebarDemo() {
  return (
    <ResizableSidebarProvider className="relative h-96 min-h-0 overflow-hidden rounded-lg border">
      <Sidebar collapsible="icon" variant="inset" className="absolute h-full">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg">
                <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-foreground font-semibold text-background">
                  A
                </span>
                <span className="font-medium">Acme Supply</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <nav aria-label="Workspace">
              <SidebarMenu>
                {pages.map(({ label, Icon }) => (
                  <SidebarMenuItem key={label}>
                    <SidebarMenuButton tooltip={label} render={<a href={`#${label.toLowerCase()}`} />}>
                      <Icon />
                      <span>{label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </nav>
          </SidebarGroup>
        </SidebarContent>
        <SidebarResizeHandle />
      </Sidebar>
      <SidebarInset>
        <header className="flex h-12 items-center border-b px-4 font-medium">Records</header>
        <div className="p-4 text-muted-foreground">Drag the sidebar&apos;s edge, or focus it and use the arrows.</div>
      </SidebarInset>
    </ResizableSidebarProvider>
  );
}
