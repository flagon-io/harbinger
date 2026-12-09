"use client";

import { ChevronsUpDownIcon, PanelLeftCloseIcon, PanelLeftOpenIcon, XIcon } from "lucide-react";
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
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { type Account, AccountAvatar, AccountMenuRoot, AccountName } from "@/app/_shell/account-menu";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { activeNavItem, navHref } from "@/lib/nav";

import { settingsNav, workspaceNav } from "./nav";

// The workspace's slug, from the address, read here in the browser's router rather than passed down from the layout:
// the layout never waits on the address itself, so its frame is drawn the moment you navigate, before the server has
// answered (Next.js's instant navigations), and only what needs the API waits, behind its skeleton.
function useWorkspaceSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

// A workspace's sidebar (shadcn's, as it ships): the workspace you're in at the top, its pages, and your account at
// the foot. On a desktop its edge drags it wider or narrower (SidebarResizeHandle), and it collapses to its icons (a
// click on that edge, the button at its foot, or Ctrl/⌘+B); a sheet on a phone. Its width and state are kept in
// cookies, which the layout reads, so it's drawn as it was left. header and footer are the
// server's, streamed in: the sidebar itself needs nothing but the workspace's address, which it reads from the router. As a phone's sheet it has the
// same switcher, pages and account, a way to close it beside the switcher, and rows tall enough for a thumb; going to
// a page closes it.
export function WorkspaceSidebar({ header, footer }: { header: ReactNode; footer: ReactNode }) {
  const slug = useWorkspaceSlug();
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const active = activeNavItem(workspaceNav, slug, pathname);
  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader className="max-md:flex-row max-md:items-center">
        <div className="min-w-0 flex-1">{header}</div>
        {isMobile && (
          <Button
            variant="ghost"
            size="icon"
            className="size-11"
            aria-label="Close menu"
            onClick={() => setOpenMobile(false)}
          >
            <XIcon />
          </Button>
        )}
      </SidebarHeader>
      <SidebarScroll>
        <SidebarGroup>
          <nav aria-label="Workspace">
            <SidebarMenu>
              {workspaceNav.map((item) => {
                const current = item === active;
                return (
                  <SidebarMenuItem key={item.id}>
                    <SidebarMenuButton
                      isActive={current}
                      tooltip={item.label}
                      className="max-md:h-11 data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand"
                      render={
                        <Link
                          href={navHref(slug, item.path)}
                          aria-current={current ? "page" : undefined}
                          onClick={() => isMobile && setOpenMobile(false)}
                        />
                      }
                    >
                      <item.icon />
                      <span>{item.label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </nav>
        </SidebarGroup>
        <SidebarGroup className="mt-auto">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                tooltip={settingsNav.label}
                className="max-md:h-11"
                render={
                  <Link href={navHref(slug, settingsNav.path)} onClick={() => isMobile && setOpenMobile(false)} />
                }
              >
                <settingsNav.icon />
                <span>{settingsNav.label}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroup>
      </SidebarScroll>
      <SidebarFooter>
        {!isMobile && <CollapseButton />}
        {footer}
      </SidebarFooter>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// Collapsing the sidebar, at its foot just above your account, which keeps the corner: the button's icon sits in the
// sidebar's icon column, so it stays exactly where it was whether the sidebar is open or collapsed, and never moves
// with the page's header. A desktop's only:
// on a phone the sidebar is a sheet, opened from the header and closed beside the switcher.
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

// The open state of a menu opened from the sidebar, the same as the button's hover, so it reads as held down.
export const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// The account row keeps its height collapsed, where shadcn's shrinks every row to an icon's: the collapse button sits
// on top of it, and stays exactly where it was either way.
const keepsHeight = "group-data-[collapsible=icon]:h-12!";

// Your account at the sidebar's foot, opening the same account menu as the site's header: beside the sidebar on a
// desktop, above it on a phone.
export function SidebarAccount({ account, docs }: { account: Account; docs: string }) {
  const { isMobile } = useSidebar();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <AccountMenuRoot
          account={account}
          docs={docs}
          side={isMobile ? "top" : "right"}
          align="end"
          render={<SidebarMenuButton size="lg" className={`${opened} ${keepsHeight}`} />}
        >
          <AccountAvatar account={account} />
          <AccountName account={account} />
          <ChevronsUpDownIcon className="ms-auto text-muted-foreground" />
        </AccountMenuRoot>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

// The page's header, inside the inset: where you are, Harbinger's mark (the way home), the workspace and the page. On a phone it starts with the button
// that opens the sidebar's sheet; on a desktop that button is at the sidebar's foot (CollapseButton).
// workspace is its name, streamed in.
export function WorkspaceHeader({ workspace }: { workspace: ReactNode }) {
  const slug = useWorkspaceSlug();
  const pathname = usePathname();
  const page = activeNavItem(workspaceNav, slug, pathname);
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className="-ms-2.5 size-11 md:hidden" />
      <Separator orientation="vertical" className="me-1 md:hidden data-vertical:h-4 data-vertical:self-center" />
      <Breadcrumb className="min-w-0">
        <BreadcrumbList className="flex-nowrap">
          <HomeCrumb />
          <BreadcrumbItem className="min-w-0">
            {page ? (
              <BreadcrumbLink className="truncate" render={<Link href={navHref(slug, "")} />}>
                {workspace}
              </BreadcrumbLink>
            ) : (
              <BreadcrumbPage className="truncate">{workspace}</BreadcrumbPage>
            )}
          </BreadcrumbItem>
          {page && (
            <>
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                <BreadcrumbPage>{page.label}</BreadcrumbPage>
              </BreadcrumbItem>
            </>
          )}
        </BreadcrumbList>
      </Breadcrumb>
    </header>
  );
}
