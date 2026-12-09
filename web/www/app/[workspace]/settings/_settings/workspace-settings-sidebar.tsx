"use client";

import {
  AppWindowIcon,
  ArrowLeftIcon,
  CreditCardIcon,
  HistoryIcon,
  MailPlusIcon,
  SlidersHorizontalIcon,
  UsersIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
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
import { Button } from "@harbinger/ui/components/ui/button";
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

import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { currentSection, type SectionGroup } from "@/lib/sections";

// A workspace's settings' pages, as groups, at its address: the workspace itself and its people first, then who and
// what else reaches it, then what it pays. A page gets its href when it exists; until then it's listed dimmed, with
// Soon, as your own settings list theirs.
export function workspaceSettingsGroups(slug: string): SectionGroup<LucideIcon>[] {
  const base = `/${slug}/settings`;
  return [
    {
      sections: [
        { label: "General", icon: SlidersHorizontalIcon, href: base },
        { label: "Members", icon: UsersIcon, href: `${base}/members` },
        { label: "Invitations", icon: MailPlusIcon, href: `${base}/invitations` },
      ],
    },
    {
      title: "Access",
      sections: [
        { label: "Apps with access", icon: AppWindowIcon },
        { label: "Security log", icon: HistoryIcon },
      ],
    },
    { title: "Billing", sections: [{ label: "Billing", icon: CreditCardIcon }] },
  ];
}

function useSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

const row = "max-md:h-11";
const active = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";

// A workspace's settings' sidebar, in place of the workspace's own, as your settings have theirs: the way back to
// the workspace at the top, the pages in their groups, and you at the foot. header and footer are the server's.
export function WorkspaceSettingsSidebar({ header, footer }: { header: ReactNode; footer: ReactNode }) {
  const slug = useSlug();
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const groups = workspaceSettingsGroups(slug);
  const current = currentSection(groups, `/${slug}/settings`, pathname);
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
        <nav aria-label="Workspace settings">
          {groups.map((group, i) => (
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

// The way back into the workspace, at the sidebar's top: its name, under an arrow back.
export function BackToWorkspace({ name }: { name: ReactNode }) {
  const slug = useSlug();
  const { isMobile, setOpenMobile } = useSidebar();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          size="lg"
          tooltip="Back to the workspace"
          render={<Link href={`/${slug}`} onClick={() => isMobile && setOpenMobile(false)} />}
        >
          <ArrowLeftIcon />
          <span className="grid min-w-0 flex-1 text-left text-sm/tight">
            <span className="truncate font-medium">{name}</span>
            <span className="truncate text-xs text-muted-foreground">Back to the workspace</span>
          </span>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// The page's header, inside the inset: the sidebar's button, then where you are: the workspace, Settings, the page.
export function WorkspaceSettingsBar({ workspace }: { workspace: ReactNode }) {
  const slug = useSlug();
  const pathname = usePathname();
  const section = currentSection(workspaceSettingsGroups(slug), `/${slug}/settings`, pathname);
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className="-ms-1.5 max-md:-ms-2.5 max-md:size-11" />
      <Separator orientation="vertical" className="me-1 data-vertical:h-4 data-vertical:self-center" />
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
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
    </header>
  );
}
