"use client";

import { FileTextIcon, HomeIcon, PanelLeftCloseIcon, PanelLeftOpenIcon, SettingsIcon, UsersIcon } from "lucide-react";

import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

const pages = [
  { label: "Home", Icon: HomeIcon },
  { label: "Records", Icon: FileTextIcon },
  { label: "Members", Icon: UsersIcon },
  { label: "Settings", Icon: SettingsIcon },
];

// A workspace's frame, as the product draws it: inset, collapsible to its icons, the workspace at the top and the
// collapse button at the foot. In the product the provider fills the window; here it's bounded to the preview
// (the provider's height, and the sidebar absolute rather than fixed).
export default function SidebarDemo() {
  return (
    <SidebarProvider className="relative h-96 min-h-0 overflow-hidden rounded-lg border">
      <Sidebar collapsible="icon" variant="inset" className="absolute h-full">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg">
                <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-foreground font-semibold tracking-tight text-background">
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
                {pages.map(({ label, Icon }, i) => (
                  <SidebarMenuItem key={label}>
                    <SidebarMenuButton
                      isActive={i === 1}
                      tooltip={label}
                      className="data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand"
                      render={<a href={`#${label.toLowerCase()}`} aria-current={i === 1 ? "page" : undefined} />}
                    >
                      <Icon />
                      <span>{label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </nav>
          </SidebarGroup>
        </SidebarContent>
        <SidebarFooter>
          <CollapseButton />
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>
      <SidebarInset>
        <header className="flex h-12 items-center gap-2 border-b px-3">
          <SidebarTrigger aria-label="Toggle the sidebar" />
          <span className="font-medium">Records</span>
        </header>
        <div className="p-4 text-muted-foreground">The page&apos;s content.</div>
      </SidebarInset>
    </SidebarProvider>
  );
}

function CollapseButton() {
  const { open, toggleSidebar } = useSidebar();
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
