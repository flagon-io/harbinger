"use client";

import { type LucideIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { type ReactNode, Suspense, use } from "react";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@harbinger/ui/components/ui/breadcrumb";
import { Button } from "@harbinger/ui/components/ui/button";
import { SidebarResizeHandle } from "@harbinger/ui/components/resizable-sidebar";
import {
  Sidebar,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@harbinger/ui/components/ui/sidebar";

import { CollapseButton } from "@/app/_shell/collapse-button";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { PageBar } from "@/app/_shell/page-bar";
import { SidebarResources } from "@/app/_shell/resources";
import { useRememberWorkspace } from "@/app/_shell/remember-workspace";
import { SidebarFoot } from "@/app/_shell/sidebar-foot";
import { SidebarScroll } from "@/app/_shell/sidebar-scroll";
import { SoonItem } from "@/app/_shell/soon";
import { SidebarEnter, SidebarSwap, useNoteAddress } from "@/app/_shell/sidebar-swap";
import { activeNavItem, navHref, type NavEntry, type NavGroup, shownGroups } from "@/lib/nav";
import type { ResourceLinks, StatusLevel } from "@/lib/resources";

import { groupApps, settingsNav, workspaceGroups, workspaceNav } from "./nav";
import { WorkspaceSettingsCrumbs, WorkspaceSettingsNav } from "./settings/_settings/workspace-settings-sidebar";

// The workspace's slug, from the address, read here in the browser's router rather than passed down from the layout:
// the layout never waits on the address itself, so its frame is drawn the moment you navigate, before the server has
// answered (Next.js's instant navigations), and only what needs the API waits, behind its skeleton.
function useWorkspaceSlug(): string {
  return useParams<{ workspace: string }>().workspace;
}

// A workspace's sidebar (shadcn's, as it ships), the one frame of every page under the workspace's address, its
// settings' included ([workspace]/layout.tsx): the workspace at the top, its pages, and at the foot the product's
// resources and the collapse button. Nothing personal: your account is in the page's header (WorkspaceHeader). Moving
// between the workspace's pages and its settings changes only its top row and its pages, never its foot. In the
// workspace's settings (/<slug>/settings and under) its top is the way back (settingsHeader) and its pages are the
// settings' (WorkspaceSettingsNav); elsewhere the switcher (header) and the workspace's pages (WorkspaceNav). The
// settings drill in from the side and back out again (SidebarSwap), by the address, so back and forward do too; and
// coming back from your own settings, a frame of their own, the workspace's pages come in from the other side.
//
// On a desktop its edge drags it wider or narrower (SidebarResizeHandle), and it collapses to its icons (a click on
// that edge, the button at its foot, or Ctrl/⌘+B); a sheet on a phone. Its width and state are kept in cookies, which
// the layout reads, so it's drawn as it was left. header, settingsHeader and access are the server's, streamed in: the
// sidebar itself needs nothing but the workspace's address, which it reads from the router. As a phone's sheet it has
// the same top, pages and foot, a way to close it beside the top, and rows tall enough for a thumb; going to a page
// closes it. It notes the workspace as the one you were last in, for your settings' way back. The resources
// (SidebarResources) are the docs, the status page and help, each where the install has it; resources.docs is the
// docs' origin, or null where the install has none. status is the install's, for the
// status page's dot. apps are the slugs of the apps the workspace has installed: each one's group of pages (nav.ts)
// comes in, in its place, once they're known, and an app the workspace hasn't installed has none.
export function WorkspaceSidebar({
  header,
  settingsHeader,
  access,
  resources,
  status,
  installed,
  apps,
}: {
  header: ReactNode;
  settingsHeader: ReactNode;
  access: ReactNode;
  resources: ResourceLinks;
  status: Promise<StatusLevel>;
  /** the apps the workspace has, by slug, streamed in: an app's group (nav.ts's groupApps) is listed once it's there */
  installed: Promise<readonly string[]>;
  apps: Promise<string[]>;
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
            main={<WorkspaceNav slug={slug} pathname={pathname} onNavigate={close} installed={installed} />}
            main={<WorkspaceNav slug={slug} pathname={pathname} onNavigate={close} apps={apps} />}
            nested={<WorkspaceSettingsNav slug={slug} pathname={pathname} onNavigate={close} access={access} />}
          />
        </SidebarEnter>
      </SidebarScroll>
      <SidebarFoot>
        <SidebarResources links={resources} status={status} />
        <CollapseButton />
      </SidebarFoot>
      <SidebarResizeHandle />
    </Sidebar>
  );
}

// The workspace's pages, in groups (nav.ts): those built link to their page, and those to come say Soon; the way into
// its settings below them, landing on their first page.
// That's a step into the settings rather than a page, so on a phone the sheet stays open, the settings' pages coming
// in it. data-swap-focus: what someone who came back out of the settings lands on. A group that's an app the workspace
// installs (groupApps) comes in once the workspace's apps are known, and only where it has the app.
// in it. data-swap-focus: what someone who came back out of the settings lands on.
function WorkspaceNav({
  slug,
  pathname,
  onNavigate,
  installed,
  apps,
}: {
  slug: string;
  pathname: string;
  onNavigate: () => void;
  installed: Promise<readonly string[]>;
  apps: Promise<string[]>;
}) {
  const active = activeNavItem(workspaceNav, slug, pathname);
  return (
    <nav aria-label="Workspace" className="flex flex-1 flex-col">
      {workspaceGroups.map((group) => {
        const app = groupApps[group.id];
        const drawn = (
          <SidebarGroup key={group.id}>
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
        );
        return app ? (
          <Suspense key={group.id} fallback={null}>
            <IfInstalled installed={installed} app={app}>
              {drawn}
            </IfInstalled>
          </Suspense>
        ) : (
          drawn
        const shown = (
          <WorkspaceNavGroup key={group.id} group={group} slug={slug} current={active?.id} onNavigate={onNavigate} />
        );
        return group.app ? (
          <Suspense key={group.id} fallback={null}>
            <InstalledOnly apps={apps} app={group.app}>
              {shown}
            </InstalledOnly>
          </Suspense>
        ) : (
          shown
        );
      })}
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

// What's an app's, where the workspace has the app.
function IfInstalled({
  installed,
  app,
  children,
}: {
  installed: Promise<readonly string[]>;
  app: string;
  children: ReactNode;
}) {
  return use(installed).includes(app) ? children : null;
// One group of the workspace's pages: those built link to their page, and those to come say Soon.
function WorkspaceNavGroup({
  group,
  slug,
  current,
  onNavigate,
}: {
  group: NavGroup<LucideIcon>;
  slug: string;
  current: string | undefined;
  onNavigate: () => void;
}) {
  return (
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
                current={current === entry.id}
                onClick={onNavigate}
              />
            </SidebarMenuItem>
          );
        })}
      </SidebarMenu>
    </SidebarGroup>
  );
}

// children, where the workspace has the app installed (apps, read once the layout's answer comes in); nothing where it
// hasn't.
function InstalledOnly({ apps, app, children }: { apps: Promise<string[]>; app: string; children: ReactNode }) {
  return shownGroups([{ app }], use(apps)).length > 0 ? children : null;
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

// The open state of a menu opened from the sidebar, the same as the button's hover, so it reads as held down.
export const opened = "data-popup-open:bg-sidebar-accent data-popup-open:text-sidebar-accent-foreground";

// The page's header, beside the sidebar, the one of every page at the workspace's address, its settings' included
// ([workspace]/layout.tsx's): where you are, and your account at its end (PageBar). On the workspace's pages,
// Harbinger's mark (the way home), the workspace and the page; in its settings, the settings' (WorkspaceSettingsCrumbs).
// Going between them changes only the breadcrumbs, never your account. workspace is its name and account your account
// button, each streamed in.
export function WorkspaceHeader({
  workspace,
  account,
  commands,
}: {
  workspace: ReactNode;
  account: ReactNode;
  /** Search, which opens the command palette, and the Ask button, where the workspace's members have the assistant. */
  commands?: ReactNode;
}) {
  const slug = useWorkspaceSlug();
  const pathname = usePathname();
  const settings = navHref(slug, settingsNav.path);
  const inSettings = pathname === settings || pathname.startsWith(`${settings}/`);
  return (
    <PageBar account={account} actions={commands}>
      {inSettings ? (
        <WorkspaceSettingsCrumbs workspace={workspace} />
      ) : (
        <WorkspaceCrumbs slug={slug} pathname={pathname} workspace={workspace} />
      )}
    </PageBar>
  );
}

function WorkspaceCrumbs({ slug, pathname, workspace }: { slug: string; pathname: string; workspace: ReactNode }) {
  const page = activeNavItem(workspaceNav, slug, pathname);
  return (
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
  );
}
