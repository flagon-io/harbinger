import { cookies } from "next/headers";
import { Suspense } from "react";

import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarInset, SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";

import { AccountButton, AccountButtonSkeleton } from "@/app/_shell/account-menu";
import { accountOf } from "@/lib/account";
import { aiPolicy, availableApps, currentUser, myWorkspaces, workspaceBySlug } from "@/lib/api";
import { aiPolicy, currentUser, installedApps, myWorkspaces, workspaceBySlug } from "@/lib/api";
import { askState } from "@/lib/palette";
import { aiPolicy, currentUser, myWorkspaces, workspaceBySlug } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import { installStatus, resourceLinks } from "@/lib/resource-links";
import { installedSlugs } from "@/lib/apps";
import { singleWorkspace } from "@/lib/workspace-mode";

import { AssistantPanel } from "./_assistant/assistant-panel";
import { CommandsProvider } from "./_palette/commands";
import { CommandPalette } from "./_palette/palette";
import { AccessNav, BackToWorkspace } from "./settings/_settings/workspace-settings-sidebar";
import { AccessNav, AccessNavSkeleton, BackToWorkspace } from "./settings/_settings/workspace-settings-sidebar";
import { WorkspaceHeader, WorkspaceSidebar } from "./workspace-sidebar";
import { WorkspaceSwitcher } from "./workspace-switcher";

// Everything at a workspace's address, its pages ((workspace)/layout.tsx) and its settings (settings/layout.tsx), in
// one frame: the sidebar, its state in cookies, and the page's header, with your account at its end. It's this
// layout's, shared by both, so moving between the workspace's pages and its settings keeps the frame as it is: only the
// sidebar's top row and pages change with the address (WorkspaceSidebar), the header's breadcrumbs (WorkspaceHeader),
// and the page under the header, which each child layout draws. Your account, in the header, is never asked for again.
//
// The frame is drawn at once, from the sidebar's cookies alone, never waiting on the address: the slug is handed down
// as a promise, read only inside each part's Suspense boundary, and the sidebar reads it from the router. What needs
// the API (the workspace, your workspaces, who you are) streams into it, each part behind a skeleton the size of what
// replaces it, from the same calls, asked once a request (lib/api.ts). The command palette and the Ask panel share the
// frame's state (CommandsProvider), so ⌘K opens the palette from any page, and the palette's Ask AI opens the panel.
export default async function WorkspaceFrame({ children, params }: LayoutProps<"/[workspace]">) {
  const jar = await cookies();
  const slug = params.then((p) => p.workspace);
  const resources = resourceLinks(process.env);
  return (
    <CommandsProvider>
      <ResizableSidebarProvider
        defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
        defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
      >
        <WorkspaceSidebar
          resources={resources}
          status={installStatus()}
          header={
            <Suspense fallback={<SidebarRowSkeleton />}>
              <Switcher slug={slug} />
    <ResizableSidebarProvider
      defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
      defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
    >
      <WorkspaceSidebar
        resources={resources}
        status={installStatus()}
        installed={installed(slug)}
        apps={appsOf(slug)}
        header={
          <Suspense fallback={<SidebarRowSkeleton />}>
            <Switcher slug={slug} />
          </Suspense>
        }
        settingsHeader={
          <BackToWorkspace
            name={
              <Suspense fallback={<Skeleton className="h-3.5 w-28" />}>
                <WorkspaceName slug={slug} />
              </Suspense>
            }
          />
        }
        access={
          <Suspense fallback={<AccessNavSkeleton />}>
            <Access slug={slug} />
          </Suspense>
        }
      />
      <SidebarInset>
        <WorkspaceHeader
          workspace={
            <Suspense fallback={<Skeleton className="h-4 w-32" />}>
              <WorkspaceName slug={slug} />
            </Suspense>
          }
          settingsHeader={
            <BackToWorkspace
              name={
                <Suspense fallback={<Skeleton className="h-3.5 w-28" />}>
                  <WorkspaceName slug={slug} />
                </Suspense>
              }
            />
          }
          access={
            <Suspense fallback={null}>
              <Access slug={slug} />
            </Suspense>
          }
        />
        <SidebarInset>
          <WorkspaceHeader
            workspace={
              <Suspense fallback={<Skeleton className="h-4 w-32" />}>
                <WorkspaceName slug={slug} />
              </Suspense>
            }
            account={
              <Suspense fallback={<AccountButtonSkeleton />}>
                <Account docs={resources.docs} />
              </Suspense>
            }
            commands={
              <Suspense fallback={null}>
                <Commands slug={slug} />
              </Suspense>
            }
          />
          {children}
        </SidebarInset>
      </ResizableSidebarProvider>
    </CommandsProvider>
  );
}

// The sidebar's top on the workspace's pages: the workspace, and the others you can switch to, but where the install
// runs a single workspace. Nothing when the workspace can't be shown: MembersOnly says why, where the page would be.
async function Switcher({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  if (singleWorkspace()) {
    return <WorkspaceSwitcher current={res.data} workspaces={[res.data]} single />;
  }
  return <WorkspaceSwitcher current={res.data} workspaces={await myWorkspaces()} single={false} />;
}

// The apps the workspace has, by slug, for the sidebar's groups that are an app's: none when they can't be loaded, so
// an app's group is left out rather than shown where it may not be.
async function installed(slug: Promise<string>): Promise<readonly string[]> {
// The slugs of the apps the workspace has installed, for the sidebar to list their pages: none where the workspace
// can't be shown, or its installations can't be read.
async function appsOf(slug: Promise<string>): Promise<string[]> {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return [];
  }
  const apps = await availableApps(res.data.id);
  return apps.ok ? installedSlugs(apps.data) : [];
  const apps = await installedApps(res.data.id);
  return apps.ok ? apps.data : [];
}

// The workspace's name, for the header's breadcrumbs, and the way back at the sidebar's top in its settings.
async function WorkspaceName({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}

// The settings' Access group, Billing and plans, where the install bills its workspaces (there, every workspace has a
// plan), and for a workspace's owners anywhere: where it doesn't bill, they see what the month would cost.
async function Access({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok && (res.data.plan || res.data.role === "owner") ? <AccessNav /> : null;
}

// The header's Search, the command palette it opens, and the Ask button and its panel. The palette's pages are the
// ones this person may open (by their role, and the workspace's plan); its Ask AI says why it can't ask where the
// assistant isn't available. The panel is only where the workspace's members have the assistant: an installation with
// a model provider, and the workspace's owners not having turned it off. Nothing for a workspace that can't be shown:
// MembersOnly says why, where the page would be.
async function Commands({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  const [user, policy] = await Promise.all([currentUser(), aiPolicy(res.data.id)]);
  if (!user) {
    return null;
  }
  const ask = askState(policy.ok ? policy.data : null);
  return (
    <>
      <CommandPalette
        slug={res.data.slug}
        workspaceId={res.data.id}
        userId={user.id}
        viewer={{ role: res.data.role, plan: Boolean(res.data.plan) }}
        ask={ask}
      />
      {ask.available && <AssistantPanel slug={res.data.slug} workspaceId={res.data.id} role={res.data.role} />}
    </>
  );
}

// The header's end: your account menu.
async function Account({ docs }: { docs: string | null }) {
  const user = await currentUser();
  if (!user) {
    return null;
  }
  return <AccountButton account={accountOf(user)} docs={docs} />;
}

// The workspace switcher's row while it loads: shadcn's own large menu button, so it's the size the row will be, open
// or collapsed to its icon, with a square for the workspace's mark.
function SidebarRowSkeleton() {
  return (
    <SidebarMenu>
      <SidebarMenuButton
        size="lg"
        className="pointer-events-none"
        render={<div aria-hidden data-skeleton="workspace" />}
      >
        <Skeleton className="size-8 rounded-lg" />
        <span className="grid flex-1 gap-1.5">
          <Skeleton className="h-3.5 w-28" />
          <Skeleton className="h-3 w-16" />
        </span>
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
