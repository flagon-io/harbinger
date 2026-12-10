"use client";

import {
  AppWindowIcon,
  ArrowLeftIcon,
  BellIcon,
  BuildingIcon,
  ChevronsUpDownIcon,
  HistoryIcon,
  KeyRoundIcon,
  MailIcon,
  MonitorSmartphoneIcon,
  PaletteIcon,
  PlusIcon,
  ShieldCheckIcon,
  UserCogIcon,
  UserRoundIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { type ReactNode, useSyncExternalStore } from "react";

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
import { Separator } from "@harbinger/ui/components/ui/separator";
import { SidebarResizeHandle } from "@harbinger/ui/components/resizable-sidebar";
import {
  Sidebar,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { type Account, AccountAvatar, AccountMenuRoot, AccountName } from "@/app/_shell/account-menu";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { CollapseButton } from "@/app/_shell/collapse-button";
import { SidebarResources } from "@/app/_shell/resources";
import { SidebarFoot } from "@/app/_shell/sidebar-foot";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { SoonItem } from "@/app/_shell/soon";
import { NewWorkspaceMark, WorkspaceMark } from "@/app/_shell/workspace-mark";
import type { Workspace } from "@/lib/api";
import { lastWorkspaceFrom, wayBack } from "@/lib/last-workspace";
import type { ResourceLinks, StatusLevel } from "@/lib/resources";
import { currentSection, type SectionGroup } from "@/lib/sections";

// Your pages, as groups: you first, then who and what can reach your account, then your workspaces (making another is
// a page of its own, /new, outside this frame), then what developers build on, then records.
// They're the person's, across every workspace, never one workspace's. A page gets its href when it exists; until then it's listed
// dimmed, with Soon, so the shape of the whole is plain before its pages.
export const settingsGroups: readonly SectionGroup<LucideIcon>[] = [
  {
    sections: [
      { label: "Profile", icon: UserRoundIcon, href: "/settings" },
      { label: "Account", icon: UserCogIcon, href: "/settings/account" },
      { label: "Appearance", icon: PaletteIcon, href: "/settings/appearance" },
      { label: "Notifications", icon: BellIcon, href: "/settings/notifications" },
    ],
  },
  {
    title: "Access",
    sections: [
      { label: "Emails", icon: MailIcon, href: "/settings/emails" },
      { label: "Password and security", icon: ShieldCheckIcon, href: "/settings/security" },
      { label: "Sessions", icon: MonitorSmartphoneIcon, href: "/settings/sessions" },
      { label: "Applications", icon: AppWindowIcon, href: "/settings/applications" },
    ],
  },
  {
    title: "Workspaces",
    sections: [{ label: "Your workspaces", icon: BuildingIcon, href: "/settings/workspaces" }],
  },
  {
    title: "Developers",
    sections: [{ label: "Personal access tokens", icon: KeyRoundIcon, href: "/settings/tokens" }],
  },
  {
    title: "Archives",
    sections: [{ label: "Security log", icon: HistoryIcon, href: "/settings/security-log" }],
  },
];

const ROOT = "/settings";

// Thumb-sized rows on a phone's sheet; the page you're on in the brand's tint, as a workspace's sidebar has it.
const row = "max-md:h-11";
const active = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";
// A menu's button while its menu is open, held down: as a workspace's sidebar draws its own.
const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// Your settings' sidebar (shadcn's, inset, as a workspace's is), headed as no workspace's is: the way back to your
// workspaces, then you where a workspace's name would be (your account menu: the theme, the docs, signing out), the
// pages in their groups, and, at the foot, a quiet way into any of your workspaces. Collapsible to its icons on a
// desktop, a sheet on a phone with a way to close it beside the way back and rows tall enough for a thumb; going to a
// page closes it. In its foot, the product's resources, as every sidebar has them (SidebarResources). back, header
// and footer are the server's, streamed in; resources and status are the install's.
export function SettingsSidebar({
  back,
  header,
  footer,
  resources,
  status,
}: {
  back: ReactNode;
  header: ReactNode;
  footer: ReactNode;
  resources: ResourceLinks;
  status: Promise<StatusLevel>;
}) {
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const current = currentSection(settingsGroups, ROOT, pathname);
  const close = () => isMobile && setOpenMobile(false);
  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader>
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1">{back}</div>
          {isMobile && (
            <Button variant="ghost" size="icon" className="size-11" aria-label="Close menu" onClick={close}>
              <XIcon />
            </Button>
          )}
        </div>
        {header}
      </SidebarHeader>
      <SidebarScroll>
        <nav aria-label="Settings">
          {settingsGroups.map((group, i) => (
            <SidebarGroup key={group.title ?? i}>
              {group.title && <SidebarGroupLabel render={<h2 />}>{group.title}</SidebarGroupLabel>}
              <SidebarMenu>
                {group.sections.map((section) =>
                  section.href ? (
                    <SidebarMenuItem key={section.label}>
                      <SidebarMenuButton
                        isActive={section === current}
                        tooltip={section.label}
                        className={`${row} ${active}`}
                        render={
                          <Link
                            href={section.href}
                            aria-current={section === current ? "page" : undefined}
                            onClick={close}
                          />
                        }
                      >
                        <section.icon />
                        <span>{section.label}</span>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ) : (
                    <SoonItem key={section.label} label={section.label} icon={section.icon} />
                  ),
                )}
              </SidebarMenu>
            </SidebarGroup>
          ))}
        </nav>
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
// making one while you're in none, otherwise home (lib/last-workspace.ts). workspaces is null when the API couldn't
// list them. Quiet, a step out of your settings rather than one of their pages. last is the cookie as the server read
// it; the browser reads it again each time the sidebar is shown, so a copy of your settings the router kept from an
// earlier visit still goes back to where you've just been.
export function BackToWorkspaces({ workspaces, last }: { workspaces: Workspace[] | null; last: string | undefined }) {
  const { isMobile, setOpenMobile } = useSidebar();
  const cookie = useSyncExternalStore(
    noSubscription,
    () => lastWorkspaceFrom(document.cookie),
    () => last,
  );
  const back = wayBack(workspaces, cookie);
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          tooltip={back.label}
          className={`${row} text-muted-foreground`}
          render={<Link href={back.href} onClick={() => isMobile && setOpenMobile(false)} />}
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

// You, under the way back, opening the same account menu as everywhere else.
export function SettingsAccount({ account, docs }: { account: Account; docs: string | null }) {
  const { isMobile } = useSidebar();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <AccountMenuRoot
          account={account}
          docs={docs}
          side={isMobile ? "bottom" : "right"}
          align="start"
          render={<SidebarMenuButton size="lg" className={opened} />}
        >
          <AccountAvatar account={account} />
          <AccountName account={account} />
          <ChevronsUpDownIcon className="ms-auto text-muted-foreground" />
        </AccountMenuRoot>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// The way into your workspaces, at the sidebar's foot: each one you're in, and making another. Quiet, as a way on
// rather than back: settings aren't any one workspace's. Nothing while you're in none: there's nothing to open, and
// making one is in the nav and at the sidebar's top.
export function OpenWorkspace({ workspaces }: { workspaces: Workspace[] }) {
  const { isMobile, setOpenMobile } = useSidebar();
  const close = () => isMobile && setOpenMobile(false);
  if (workspaces.length === 0) {
    return null;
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

// The page's header, inside the inset: on a phone the sidebar's button, then where you are: Harbinger's mark (the way
// home), Your settings and the page, never a workspace. On a desktop the sidebar collapses from its foot
// (CollapseButton).
export function SettingsBar() {
  const pathname = usePathname();
  const section = currentSection(settingsGroups, ROOT, pathname);
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className="-ms-2.5 size-11 md:hidden" />
      <Separator orientation="vertical" className="me-1 md:hidden data-vertical:h-4 data-vertical:self-center" />
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
          <HomeCrumb />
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
    </header>
  );
}
