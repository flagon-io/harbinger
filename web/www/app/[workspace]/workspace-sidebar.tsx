"use client";

import {
  ArrowUpRightIcon,
  BlocksIcon,
  ChevronsUpDownIcon,
  type LucideIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  XIcon,
} from "lucide-react";
import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { Fragment, type ReactNode } from "react";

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
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { type Account, AccountAvatar, AccountMenuRoot, AccountName } from "@/app/_shell/account-menu";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { SoonItem } from "@/app/_shell/soon";
import { activeNavItem, entryHref, navHref, type NavEntry } from "@/lib/nav";

import { settingsNav, workspaceGroups, workspaceNav } from "./nav";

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
// a page closes it. Its pages are the core's, in groups (nav.ts): those built link to their page, and those to come say
// Soon; the modules' group, with none installed, says they come later. docs is the docs' origin, for the API's
// reference.
export function WorkspaceSidebar({ header, footer, docs }: { header: ReactNode; footer: ReactNode; docs: string }) {
  const slug = useWorkspaceSlug();
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const active = activeNavItem(workspaceNav, slug, pathname);
  const close = () => isMobile && setOpenMobile(false);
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
        <nav aria-label="Workspace" className="flex flex-1 flex-col">
          {workspaceGroups.map((group, i) => (
            <Fragment key={group.id}>
              <SidebarGroup>
                {group.label && <SidebarGroupLabel render={<h2 />}>{group.label}</SidebarGroupLabel>}
                <SidebarMenu>
                  {group.entries.map((entry) =>
                    entry.to ? (
                      <SidebarMenuItem key={entry.id}>
                        <EntryLink
                          entry={entry}
                          href={entryHref(entry.to, slug, docs)}
                          current={"path" in entry.to && active?.id === entry.id}
                          onClick={close}
                        />
                      </SidebarMenuItem>
                    ) : (
                      <SoonItem key={entry.id} label={entry.label} icon={entry.icon} />
                    ),
                  )}
                </SidebarMenu>
              </SidebarGroup>
              {i === 0 && <ModulesEmpty />}
            </Fragment>
          ))}
          <SidebarGroup className="mt-auto">
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton
                  tooltip={settingsNav.label}
                  className={row}
                  render={<Link href={navHref(slug, settingsNav.path)} onClick={close} />}
                >
                  <settingsNav.icon />
                  <span>{settingsNav.label}</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroup>
        </nav>
      </SidebarScroll>
      <SidebarFooter>
        {!isMobile && <CollapseButton />}
        {footer}
      </SidebarFooter>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// Thumb-sized rows on a phone's sheet; the page you're on in the brand's tint.
const row = "max-md:h-11";
const current = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";

// An entry that's built: a link to its page, the docs' marked as leaving for them. Collapsed, its tooltip names it.
function EntryLink({
  entry,
  href,
  current: isCurrent,
  onClick,
}: {
  entry: NavEntry<LucideIcon>;
  href: string;
  current: boolean;
  onClick: () => void;
}) {
  const docs = entry.to !== undefined && "docs" in entry.to;
  return (
    <SidebarMenuButton
      isActive={isCurrent}
      tooltip={entry.label}
      className={`${row} ${current}`}
      render={
        docs ? (
          <a href={href} aria-label={`${entry.label}, in the docs`} />
        ) : (
          <Link href={href} aria-current={isCurrent ? "page" : undefined} onClick={onClick} />
        )
      }
    >
      <entry.icon />
      <span className="min-w-0 flex-1 truncate">{entry.label}</span>
      {docs && <ArrowUpRightIcon aria-hidden className="text-muted-foreground" />}
    </SidebarMenuButton>
  );
}

// Where a workspace's modules will be listed, each a group of its own, saying honestly that there are none yet and
// that they come later: there's no page to send anyone to. Collapsed to its icon, a row that says the same in its
// tooltip; open, a line under it saying what a module is.
function ModulesEmpty() {
  return (
    <SidebarGroup>
      <SidebarGroupLabel render={<h2 />}>Modules</SidebarGroupLabel>
      <SidebarMenu>
        <SoonItem label="No modules yet" icon={BlocksIcon} />
      </SidebarMenu>
      <p className="px-2 pt-1 text-xs/relaxed text-pretty text-muted-foreground group-data-[collapsible=icon]:hidden">
        Modules add what your business works with. They come later.
      </p>
    </SidebarGroup>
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
