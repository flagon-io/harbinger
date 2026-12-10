"use client";

import { BlocksIcon, ChevronsUpDownIcon, type LucideIcon, XIcon } from "lucide-react";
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
import { CollapseButton } from "@/app/_shell/collapse-button";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { SidebarResources } from "@/app/_shell/resources";
import { useRememberWorkspace } from "@/app/_shell/remember-workspace";
import { SidebarFoot } from "@/app/_shell/sidebar-foot";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { SoonItem } from "@/app/_shell/soon";
import { SidebarEnter, SidebarSwap, useNoteAddress } from "@/app/_shell/sidebar-swap";
import { activeNavItem, navHref, type NavEntry } from "@/lib/nav";
import type { ResourceLinks, StatusLevel } from "@/lib/resources";

import { settingsNav, workspaceGroups, workspaceNav } from "./nav";
import { WorkspaceSettingsNav } from "./settings/_settings/workspace-settings-sidebar";

// The workspace's slug, from the address, read here in the browser's router rather than passed down from the layout:
// the layout never waits on the address itself, so its frame is drawn the moment you navigate, before the server has
// answered (Next.js's instant navigations), and only what needs the API waits, behind its skeleton.
function useWorkspaceSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

// A workspace's sidebar (shadcn's, as it ships), the one frame of every page under the workspace's address, its
// settings' included ([workspace]/layout.tsx): the workspace at the top, its pages, and at the foot the product's
// resources, the collapse button and your account. Moving between the workspace's pages and its settings changes only
// its top row and its pages, never its foot: the account there stays as it was, never loading again. In the
// workspace's settings (/<slug>/settings and under) its top is the way back (settingsHeader) and its pages are the
// settings' (WorkspaceSettingsNav); elsewhere the switcher (header) and the workspace's pages (WorkspaceNav). The
// settings drill in from the side and back out again (SidebarSwap), by the address, so back and forward do too; and
// coming back from your own settings, a frame of their own, the workspace's pages come in from the other side.
//
// On a desktop its edge drags it wider or narrower (SidebarResizeHandle), and it collapses to its icons (a click on
// that edge, the button at its foot, or Ctrl/⌘+B); a sheet on a phone. Its width and state are kept in cookies, which
// the layout reads, so it's drawn as it was left. header, settingsHeader, footer and access are the server's, streamed in: the
// sidebar itself needs nothing but the workspace's address, which it reads from the router. As a phone's sheet it has
// the same top, pages and foot, a way to close it beside the top, and rows tall enough for a thumb; going to a page
// closes it. It notes the workspace as the one you were last in, for your settings' way back. The resources
// (SidebarResources) are the docs, the status page and help, each where the install has it; resources.docs is the
// docs' origin, or null where the install has none. status is the install's, for the
// status page's dot.
export function WorkspaceSidebar({
  header,
  settingsHeader,
  footer,
  access,
  resources,
  status,
}: {
  header: ReactNode;
  settingsHeader: ReactNode;
  footer: ReactNode;
  access: ReactNode;
  resources: ResourceLinks;
  status: Promise<StatusLevel>;
}) {
  const slug = useWorkspaceSlug();
  useRememberWorkspace(slug);
  const pathname = usePathname();
  const { isMobile, setOpenMobile } = useSidebar();
  const close = () => isMobile && setOpenMobile(false);
  useNoteAddress(pathname);
  const settings = navHref(slug, settingsNav.path);
  const inSettings = pathname === settings || pathname.startsWith(`${settings}/`);
  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader className="max-md:flex-row max-md:items-center">
        <SidebarEnter side="start" came={fromYourSettings} className="min-w-0 flex-1">
          <SidebarSwap inner={inSettings} main={header} nested={settingsHeader} />
        </SidebarEnter>
        {isMobile && (
          <Button variant="ghost" size="icon" className="size-11" aria-label="Close menu" onClick={close}>
            <XIcon />
          </Button>
        )}
      </SidebarHeader>
      <SidebarScroll>
        <SidebarEnter side="start" came={fromYourSettings} className="flex flex-1 flex-col">
          <SidebarSwap
            focus
            inner={inSettings}
            className="flex-1"
            main={<WorkspaceNav slug={slug} pathname={pathname} onNavigate={close} />}
            nested={<WorkspaceSettingsNav slug={slug} pathname={pathname} onNavigate={close} access={access} />}
          />
        </SidebarEnter>
      </SidebarScroll>
      <SidebarFoot>
        <SidebarResources links={resources} status={status} />
        <CollapseButton />
        <div data-sidebar-account="">{footer}</div>
      </SidebarFoot>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// The workspace's pages, in groups (nav.ts): those built link to their page, and those to come say Soon; the modules'
// group, with none installed, says they come later; the way into its settings below them, landing on their first page.
// That's a step into the settings rather than a page, so on a phone the sheet stays open, the settings' pages coming
// in it. data-swap-focus: what someone who came back out of the settings lands on.
function WorkspaceNav({ slug, pathname, onNavigate }: { slug: string; pathname: string; onNavigate: () => void }) {
  const active = activeNavItem(workspaceNav, slug, pathname);
  return (
    <nav aria-label="Workspace" className="flex flex-1 flex-col">
      {workspaceGroups.map((group, i) => (
        <Fragment key={group.id}>
          <SidebarGroup>
            {group.label && <SidebarGroupLabel render={<h2 />}>{group.label}</SidebarGroupLabel>}
            <SidebarMenu>
              {group.entries.map((entry) => {
                if (!entry.to) {
                  return <SoonItem key={entry.id} label={entry.label} icon={entry.icon} />;
                }
                return (
                  <SidebarMenuItem key={entry.id}>
                    <EntryLink
                      entry={entry}
                      href={navHref(slug, entry.to.path)}
                      current={active?.id === entry.id}
                      onClick={onNavigate}
                    />
                  </SidebarMenuItem>
                );
              })}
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
              render={<Link href={navHref(slug, settingsNav.home)} data-swap-focus="" />}
            >
              <settingsNav.icon />
              <span>{settingsNav.label}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarGroup>
    </nav>
  );
}

// Coming from your own settings (/settings and under), a frame of their own: the workspace's pages come in from the
// start, back out of them.
const fromYourSettings = (path: string) => path === "/settings" || path.startsWith("/settings/");

// Thumb-sized rows on a phone's sheet; the page you're on in the brand's tint.
const row = "max-md:h-11";
const current = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";

// An entry that's built: a link to its page. Collapsed, its tooltip names it.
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
  return (
    <SidebarMenuButton
      isActive={isCurrent}
      tooltip={entry.label}
      className={`${row} ${current}`}
      render={<Link href={href} aria-current={isCurrent ? "page" : undefined} onClick={onClick} />}
    >
      <entry.icon />
      <span className="min-w-0 flex-1 truncate">{entry.label}</span>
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

// The open state of a menu opened from the sidebar, the same as the button's hover, so it reads as held down.
export const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// The account row keeps its height collapsed, where shadcn's shrinks every row to an icon's: the collapse button sits
// on top of it, and stays exactly where it was either way.
const keepsHeight = "group-data-[collapsible=icon]:h-12!";

// Your account at the sidebar's foot, opening the same account menu as your settings' sidebar: beside the sidebar on a
// desktop, above it on a phone.
export function SidebarAccount({ account, docs }: { account: Account; docs: string | null }) {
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
