import { cookies } from "next/headers";
import { Suspense } from "react";

import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";

import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, workspaceBySlug } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import { installStatus, resourceLinks } from "@/lib/resource-links";

import { AccessNav, BackToWorkspace } from "./settings/_settings/workspace-settings-sidebar";
import { SidebarAccount, WorkspaceSidebar } from "./workspace-sidebar";
import { WorkspaceSwitcher } from "./workspace-switcher";

// Everything at a workspace's address, its pages ((workspace)/layout.tsx) and its settings (settings/layout.tsx), in
// one frame: the sidebar, its state in cookies, and its foot (the product's resources, the collapse button and your
// account). It's this layout's, shared by both, so moving between the workspace's pages and its settings keeps the
// frame as it is: only the sidebar's top row and pages change with the address (WorkspaceSidebar), and the page beside
// it, which each child layout draws (its header, and the page). Your account, at the foot, is never asked for again.
//
// The frame is drawn at once, from the sidebar's cookies alone, never waiting on the address: the slug is handed down
// as a promise, read only inside each part's Suspense boundary, and the sidebar reads it from the router. What needs
// the API (the workspace, your workspaces, who you are) streams into it, each part behind a skeleton the size of what
// replaces it, from the same calls, asked once a request (lib/api.ts).
export default async function WorkspaceFrame({ children, params }: LayoutProps<"/[workspace]">) {
  const jar = await cookies();
  const slug = params.then((p) => p.workspace);
  const resources = resourceLinks(process.env);
  return (
    <ResizableSidebarProvider
      defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
      defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
      data-private
    >
      <WorkspaceSidebar
        resources={resources}
        status={installStatus()}
        header={
          <Suspense fallback={<SidebarRowSkeleton square />}>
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
          <Suspense fallback={null}>
            <Access slug={slug} />
          </Suspense>
        }
        footer={
          <Suspense fallback={<SidebarRowSkeleton />}>
            <Account docs={resources.docs} />
          </Suspense>
        }
      />
      {children}
    </ResizableSidebarProvider>
  );
}

// The sidebar's top on the workspace's pages: the workspace, and the others you can switch to. Nothing when the
// workspace can't be shown: MembersOnly says why, where the page would be.
async function Switcher({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  return <WorkspaceSwitcher current={res.data} workspaces={await myWorkspaces()} />;
}

// The workspace's name, for the way back at the sidebar's top in its settings.
async function WorkspaceName({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}

// The settings' Access group, Billing and plans, where the install bills its workspaces: there, every workspace has a
// plan.
async function Access({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok && res.data.plan ? <AccessNav /> : null;
}

// The sidebar's foot: you, and your account menu.
async function Account({ docs }: { docs: string | null }) {
  const user = await currentUser();
  if (!user) {
    return null;
  }
  return <SidebarAccount account={accountOf(user)} docs={docs} />;
}

// A row of the sidebar (the workspace's, or yours) while it loads: shadcn's own large menu button, so it's the size
// the row will be, open or collapsed to its icon; square for a workspace's mark, round for an avatar.
function SidebarRowSkeleton({ square = false }: { square?: boolean }) {
  return (
    <SidebarMenu>
      <SidebarMenuButton
        size="lg"
        className="pointer-events-none"
        render={<div aria-hidden data-skeleton={square ? "workspace" : "account"} />}
      >
        <Skeleton className={square ? "size-8 rounded-lg" : "size-8 rounded-full"} />
        <span className="grid flex-1 gap-1.5">
          <Skeleton className="h-3.5 w-28" />
          <Skeleton className="h-3 w-16" />
        </span>
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
