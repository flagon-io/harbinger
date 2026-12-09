"use client";

import {
  AppWindowIcon,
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
import type { ReactNode } from "react";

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
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { type Account, AccountAvatar, AccountMenuRoot, AccountName } from "@/app/_shell/account-menu";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import type { Workspace } from "@/lib/api";
import { currentSection, type SectionGroup } from "@/lib/sections";

// Your settings' pages, as groups: you first, then who and what can reach your account (the workspaces you're in
// among them), then what developers build on, then records. They're the person's, across every workspace, never one
// workspace's. A page gets its href when it exists; until then it's listed dimmed, with Soon, so the shape of the
// whole is plain before its pages.
export const settingsGroups: readonly SectionGroup<LucideIcon>[] = [
  {
    sections: [
      { label: "Profile", icon: UserRoundIcon, href: "/settings" },
      { label: "Account", icon: UserCogIcon },
      { label: "Appearance", icon: PaletteIcon, href: "/settings/appearance" },
      { label: "Notifications", icon: BellIcon },
    ],
  },
  {
    title: "Access",
    sections: [
      { label: "Emails", icon: MailIcon, href: "/settings/emails" },
      { label: "Password and security", icon: ShieldCheckIcon, href: "/settings/security" },
      { label: "Sessions", icon: MonitorSmartphoneIcon, href: "/settings/sessions" },
      { label: "Workspaces", icon: BuildingIcon, href: "/settings/workspaces" },
    ],
  },
  {
    title: "Developers",
    sections: [
      { label: "Personal access tokens", icon: KeyRoundIcon, href: "/settings/tokens" },
      { label: "Applications", icon: AppWindowIcon },
    ],
  },
  {
    title: "Archives",
    sections: [{ label: "Security log", icon: HistoryIcon }],
  },
];

const ROOT = "/settings";

// Thumb-sized rows on a phone's sheet; the page you're on in the brand's tint, as a workspace's sidebar has it.
const row = "max-md:h-11";
const active = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";
// A menu's button while its menu is open, held down: as a workspace's sidebar draws its own.
const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// Your settings' sidebar (shadcn's, inset, as a workspace's is): you at the top (your account menu: the theme, the
// docs, signing out), the pages in their groups, and, at the foot, a quiet way into any of your workspaces.
// Collapsible to its icons on a desktop, a sheet on a phone with a way to close it and rows tall enough for a thumb;
// going to a page closes it. header and footer are the server's, streamed in.
export function SettingsSidebar({ header, footer }: { header: ReactNode; footer: ReactNode }) {
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const current = currentSection(settingsGroups, ROOT, pathname);
  const close = () => isMobile && setOpenMobile(false);
  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader className="max-md:flex-row max-md:items-center">
        <div className="min-w-0 flex-1">{header}</div>
        {isMobile && (
          <Button variant="ghost" size="icon" className="size-11" aria-label="Close menu" onClick={close}>
            <XIcon />
          </Button>
        )}
      </SidebarHeader>
      <SidebarScroll>
        <nav aria-label="Settings">
          {settingsGroups.map((group, i) => (
            <SidebarGroup key={group.title ?? i}>
              {group.title && <SidebarGroupLabel render={<h2 />}>{group.title}</SidebarGroupLabel>}
              <SidebarMenu>
                {group.sections.map((section) => (
                  <SidebarMenuItem key={section.label}>
                    {section.href ? (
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
                    ) : (
                      <>
                        <SidebarMenuButton aria-disabled className={`${row} pe-14`} render={<span />}>
                          <section.icon />
                          <span>{section.label}</span>
                        </SidebarMenuButton>
                        <SidebarMenuBadge className="border font-normal text-muted-foreground max-md:top-3">
                          Soon
                        </SidebarMenuBadge>
                      </>
                    )}
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroup>
          ))}
        </nav>
      </SidebarScroll>
      <SidebarFooter>{footer}</SidebarFooter>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// You, at the sidebar's top, opening the same account menu as everywhere else.
export function SettingsAccount({ account, docs }: { account: Account; docs: string }) {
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
// rather than back: settings aren't any one workspace's.
export function OpenWorkspace({ workspaces }: { workspaces: Workspace[] }) {
  const { isMobile, setOpenMobile } = useSidebar();
  const close = () => isMobile && setOpenMobile(false);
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
          <DropdownMenuContent side={isMobile ? "top" : "right"} align="end" sideOffset={8} className="min-w-60">
            {workspaces.length > 0 && (
              <>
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
              </>
            )}
            <DropdownMenuItem render={<Link href="/new" onClick={close} />}>
              <PlusIcon />
              New workspace
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// The page's header, inside the inset: the sidebar's button, then where you are: Harbinger's mark (the way home),
// Settings and the page.
export function SettingsBar() {
  const pathname = usePathname();
  const section = currentSection(settingsGroups, ROOT, pathname);
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className="-ms-1.5 max-md:-ms-2.5 max-md:size-11" />
      <Separator orientation="vertical" className="me-1 data-vertical:h-4 data-vertical:self-center" />
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
          <HomeCrumb />
          <BreadcrumbItem>{section ? "Settings" : <BreadcrumbPage>Settings</BreadcrumbPage>}</BreadcrumbItem>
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
