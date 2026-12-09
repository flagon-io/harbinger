"use client";

import { CheckIcon, ChevronsUpDownIcon } from "lucide-react";
import Link from "next/link";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from "@harbinger/ui/components/ui/sidebar";

import { NewWorkspaceMark, WorkspaceMark } from "@/app/_shell/workspace-mark";
import type { Workspace } from "@/lib/api";

import { opened } from "./workspace-sidebar";

// The workspace you're in, at the top of its sidebar, with your place in it; open, every workspace you belong to, to
// switch to, and a way to make another. Each is a link, so it's prefetched like any other.
export function WorkspaceSwitcher({ current, workspaces }: { current: Workspace; workspaces: Workspace[] }) {
  const { isMobile, setOpenMobile } = useSidebar();
  const close = () => isMobile && setOpenMobile(false);
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger render={<SidebarMenuButton size="lg" className={opened} />}>
            <WorkspaceMark name={current.name} />
            <span className="grid min-w-0 flex-1 text-left text-sm/tight">
              <span className="truncate font-medium">{current.name}</span>
              <span className="truncate text-xs text-muted-foreground capitalize">{current.role}</span>
            </span>
            <ChevronsUpDownIcon className="ms-auto text-muted-foreground" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side={isMobile ? "bottom" : "right"}
            align="start"
            sideOffset={8}
            className="w-max max-w-80 min-w-64"
          >
            <DropdownMenuGroup>
              <DropdownMenuLabel>Workspaces</DropdownMenuLabel>
              {workspaces.map((w) => (
                <DropdownMenuItem key={w.id} render={<Link href={`/${w.slug}`} onClick={close} />}>
                  <WorkspaceMark name={w.name} small />
                  <span className="flex-1 truncate">{w.name}</span>
                  {w.id === current.id && <CheckIcon aria-label="Current" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem render={<Link href="/new" onClick={close} />}>
              <NewWorkspaceMark />
              New workspace
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
