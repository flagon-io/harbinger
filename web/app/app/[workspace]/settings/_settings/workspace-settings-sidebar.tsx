"use client";

import { ChevronLeftIcon } from "lucide-react";
import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import type { ReactNode } from "react";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@harbinger/ui/components/ui/breadcrumb";
import {
  SidebarGroup,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SettingsGroups } from "@/app/_shell/settings-groups";
import { currentSection } from "@/lib/sections";
import { accessGroup, workspaceSettingsGroups } from "@/lib/settings-nav";

function useSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

// A workspace's settings' pages in its sidebar, in place of the workspace's own (WorkspaceSidebar swaps them, and its
// top, and keeps its foot), grouped as lib/settings-nav.ts has them. Going to a page calls onNavigate, which closes a
// phone's sheet. access is the server's, streamed in after General (AccessNav): whether it lists Billing and plans
// beside Roles is the install's to say, which only the API knows.
export function WorkspaceSettingsNav({
  slug,
  pathname,
  onNavigate,
  access,
}: {
  slug: string;
  pathname: string;
  onNavigate: () => void;
  access?: ReactNode;
}) {
  const [general, , ...rest] = workspaceSettingsGroups(slug, { billing: false });
  const current = currentSection(workspaceSettingsGroups(slug, { billing: true }), `/${slug}/settings`, pathname);
  return (
    <nav aria-label="Workspace settings">
      <SettingsGroups groups={[general]} current={current} onNavigate={onNavigate} />
      {access}
      <SettingsGroups groups={rest} current={current} onNavigate={onNavigate} />
    </nav>
  );
}

// The Access group, in the sidebar: Billing and plans where the install bills its workspaces, and Roles, current on
// either.
export function AccessNav({ billing }: { billing: boolean }) {
  const slug = useSlug();
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const group = accessGroup(slug, { billing });
  return (
    <SettingsGroups
      groups={[group]}
      current={currentSection([group], `/${slug}/settings`, pathname)}
      onNavigate={() => isMobile && setOpenMobile(false)}
    />
  );
}

// The Access group's place while the API says what it lists: its heading and two rows, the size of what replaces them
// where the workspace has a plan, so the groups under it don't jump when it arrives.
export function AccessNavSkeleton() {
  return (
    <SidebarGroup className="py-1" aria-hidden>
      <div className="flex h-8 items-center px-2">
        <Skeleton className="h-3 w-14" />
      </div>
      <div className={cn("flex h-9 items-center gap-2 px-2", tapHeight)}>
        <Skeleton className="size-4 rounded-md" />
        <Skeleton className="h-4 w-32" />
      </div>
      <div className={cn("flex h-9 items-center gap-2 px-2", tapHeight)}>
        <Skeleton className="size-4 rounded-md" />
        <Skeleton className="h-4 w-12" />
      </div>
    </SidebarGroup>
  );
}

// The way back into the workspace, at the sidebar's top: Settings, under an arrow back, and the workspace it's
// back to. A step back out of the settings rather than a page, so on a phone the sheet stays open, the workspace's
// pages coming back in it. data-swap-focus: what someone who came out of the workspace's pages lands on.
export function BackToWorkspace({ name }: { name: ReactNode }) {
  const slug = useSlug();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          size="lg"
          tooltip="Back to the workspace"
          render={<Link href={`/${slug}`} data-swap-focus="" />}
        >
          <ChevronLeftIcon />
          <span className="grid min-w-0 flex-1 text-left text-sm/tight">
            <span className="truncate font-medium">Settings</span>
            <span className="truncate text-xs text-muted-foreground">
              <span className="sr-only">Back to the workspace, </span>
              {name}
            </span>
          </span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// Where you are in a workspace's settings, in the page's header (WorkspaceHeader's, there): Harbinger's mark (the way
// home), the workspace, Settings, the page, as every other header in the product has it.
export function WorkspaceSettingsCrumbs({ workspace }: { workspace: ReactNode }) {
  const slug = useSlug();
  const pathname = usePathname();
  const section = currentSection(workspaceSettingsGroups(slug, { billing: true }), `/${slug}/settings`, pathname);
  return (
    <Breadcrumb className="min-w-0">
      <BreadcrumbList className="flex-nowrap">
        <HomeCrumb href={`/${slug}`} />
        <BreadcrumbItem className="min-w-0 max-sm:hidden">
          <BreadcrumbLink className="truncate" render={<Link href={`/${slug}`} />}>
            {workspace}
          </BreadcrumbLink>
        </BreadcrumbItem>
        <BreadcrumbSeparator className="max-sm:hidden" />
        <BreadcrumbItem>Settings</BreadcrumbItem>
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
  );
}
