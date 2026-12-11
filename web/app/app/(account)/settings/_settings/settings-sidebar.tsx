"use client";

import { ArrowLeftIcon, BuildingIcon, ChevronsUpDownIcon, PlusIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { type ReactNode, useSyncExternalStore } from "react";

import { SidebarResizeHandle } from "@harbinger/ui/components/resizable-sidebar";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@harbinger/ui/components/ui/breadcrumb";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import {
  Sidebar,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";
import { tapHeight, tapSize } from "@harbinger/ui/lib/tap";

import { HomeCrumb } from "@/app/_shell/home-crumb";
import { CollapseButton } from "@/app/_shell/collapse-button";
import { PageBar } from "@/app/_shell/page-bar";
import { SidebarResources } from "@/app/_shell/resources";
import { SidebarFoot } from "@/app/_shell/sidebar-foot";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { SettingsGroups } from "@/app/_shell/settings-groups";
import { SidebarEnter, useNoteAddress } from "@/app/_shell/sidebar-swap";
import { NewWorkspaceMark, WorkspaceMark } from "@/app/_shell/workspace-mark";
import type { Workspace } from "@/lib/api";
import { lastWorkspaceFrom, wayBack } from "@/lib/last-workspace";
import type { ResourceLinks, StatusLevel } from "@/lib/resources";
import { currentSection } from "@/lib/sections";
import { linkPrefetch } from "@/lib/session";
import { personalSettings } from "@/lib/settings-nav";

const ROOT = "/settings";

// Arriving from anywhere but your settings: a workspace, or making one.
const fromElsewhere = (path: string) => path !== ROOT && !path.startsWith(`${ROOT}/`);

// Thumb-sized rows on a phone's sheet.
const row = tapHeight;
// A menu's button while its menu is open, held down: as a workspace's sidebar draws its own.
const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// Your settings' sidebar (shadcn's, inset, as a workspace's is), headed as no workspace's is: the way back to your
// workspaces where a workspace's name would be, the pages in their groups (lib/settings-nav.ts), and, at the foot, a
// quiet way into any of your workspaces. Your account menu is where it is on every page, at the end of the page's
// header (SettingsBar), never in the sidebar. Arriving from anywhere else, its top and pages come in from the end, as
// a workspace's settings drill in (SidebarEnter). Collapsible to its icons on a desktop, a sheet on a phone with a way
// to close it beside the way back and rows tall enough for a thumb; going to a page closes it. In its foot, the
// product's resources, as every sidebar has them (SidebarResources). back and footer are the server's, streamed in;
// resources and status are the install's, and so is single: whether it runs a single workspace, where your settings
// list no Workspaces.
export function SettingsSidebar({
  back,
  footer,
  resources,
  status,
  single,
}: {
  back: ReactNode;
  footer: ReactNode;
  resources: ResourceLinks;
  status: Promise<StatusLevel>;
  single: boolean;
}) {
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  useNoteAddress(pathname);
  const groups = personalSettings({ single });
  const current = currentSection(groups, ROOT, pathname);
  const close = () => isMobile && setOpenMobile(false);
  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader>
        <SidebarEnter side="end" came={fromElsewhere} className="flex items-center gap-2">
          <div className="min-w-0 flex-1">{back}</div>
          {isMobile && (
            <Button variant="ghost" size="icon" className={tapSize} aria-label="Close menu" onClick={close}>
              <XIcon />
            </Button>
          )}
        </SidebarEnter>
      </SidebarHeader>
      <SidebarScroll>
        <SidebarEnter side="end" came={fromElsewhere}>
          <nav aria-label="Settings">
            <SettingsGroups groups={groups} current={current} onNavigate={close} />
          </nav>
        </SidebarEnter>
      </SidebarScroll>
      <SidebarFoot>
        <SidebarResources links={resources} status={status} />
        <CollapseButton />
        {footer}
      </SidebarFoot>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// The way back to your workspaces, at the sidebar's very top: to the one you came from while you're still in it,
// making one while you're in none, otherwise home (lib/last-workspace.ts); where the install runs a single workspace
// (single), to it. workspaces is null when the API couldn't list them. Quiet, a step out of your settings rather than one of their pages. last is the cookie as the server read
// it; the browser reads it again each time the sidebar is shown, so a copy of your settings the router kept from an
// earlier visit still goes back to where you've just been.
export function BackToWorkspaces({
  workspaces,
  last,
  single,
}: {
  workspaces: Workspace[] | null;
  last: string | undefined;
  single: boolean;
}) {
  const { isMobile, setOpenMobile } = useSidebar();
  const back = useWayBack(workspaces, last, single);
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          tooltip={back.label}
          className={`${row} text-muted-foreground`}
          render={
            <Link
              href={back.href}
              prefetch={linkPrefetch(back.href)}
              onClick={() => isMobile && setOpenMobile(false)}
            />
          }
        >
          {back.make ? <PlusIcon /> : <ArrowLeftIcon />}
          <span className="truncate">{back.label}</span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// Nothing tells a page when a cookie changes; it's read again whenever the sidebar is drawn or shown.
const noSubscription = () => () => {};

// The way back (wayBack), from the cookie as the browser has it now, or as the server read it (last) while drawing.
function useWayBack(workspaces: Workspace[] | null, last: string | undefined, single: boolean) {
  const cookie = useSyncExternalStore(
    noSubscription,
    () => lastWorkspaceFrom(document.cookie),
    () => last,
  );
  return wayBack(workspaces, cookie, single);
}

// The header's mark in your settings: home to the workspace you came from, as the sidebar's way back goes, read again
// each time it's shown for the same reason. Streamed in once your workspaces are listed; the plain mark, to /, until.
export function SettingsHome({
  workspaces,
  last,
  single,
}: {
  workspaces: Workspace[] | null;
  last: string | undefined;
  single: boolean;
}) {
  return <HomeCrumb href={useWayBack(workspaces, last, single).href} />;
}

// The way into your workspaces, at the sidebar's foot: each one you're in, and making another. Quiet, as a way on
// rather than back: settings aren't any one workspace's. Nothing while you're in none: there's nothing to open, and
// making one is in the nav and at the sidebar's top. Where the install runs a single workspace (single), the way into
// it alone: there's nothing to choose between, or to make.
export function OpenWorkspace({ workspaces, single }: { workspaces: Workspace[]; single: boolean }) {
  const { isMobile, setOpenMobile } = useSidebar();
  const close = () => isMobile && setOpenMobile(false);
  if (workspaces.length === 0) {
    return null;
  }
  if (single) {
    const [only] = workspaces;
    return (
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton
            tooltip={`Open ${only.name}`}
            className={`${row} text-muted-foreground`}
            render={<Link href={`/${only.slug}`} onClick={close} />}
          >
            <BuildingIcon />
            <span className="truncate">Open {only.name}</span>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    );
  }
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <SidebarMenuButton tooltip="Open a workspace" className={`${row} text-muted-foreground ${opened}`} />
            }
          >
            <BuildingIcon />
            <span>Open a workspace</span>
            <ChevronsUpDownIcon className="ms-auto" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side={isMobile ? "top" : "right"}
            align="end"
            sideOffset={8}
            className="w-max max-w-80 min-w-64"
          >
            <DropdownMenuGroup>
              <DropdownMenuLabel>Your workspaces</DropdownMenuLabel>
              {workspaces.map((w) => (
                <DropdownMenuItem key={w.id} render={<Link href={`/${w.slug}`} onClick={close} />}>
                  <WorkspaceMark name={w.name} small />
                  <span className="flex-1 truncate">{w.name}</span>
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

// The page's header, inside the inset (PageBar): where you are, Harbinger's mark (the way home), Your settings and the
// page, never a workspace; and your account at its end, as on every page. home is the mark (SettingsHome) and account
// your account button, each streamed in; single is whether the install runs a single workspace, as the sidebar has it.
export function SettingsBar({ home, account, single }: { home: ReactNode; account: ReactNode; single: boolean }) {
  const pathname = usePathname();
  const section = currentSection(personalSettings({ single }), ROOT, pathname);
  return (
    <PageBar account={account}>
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
          {home}
          <BreadcrumbItem className="shrink-0">
            {section ? "Your settings" : <BreadcrumbPage>Your settings</BreadcrumbPage>}
          </BreadcrumbItem>
          {section && (
            <>
              <BreadcrumbSeparator />
              <BreadcrumbItem className="min-w-0">
                <BreadcrumbPage className="truncate">{section.label}</BreadcrumbPage>
              </BreadcrumbItem>
            </>
          )}
        </BreadcrumbList>
      </Breadcrumb>
    </PageBar>
  );
}
