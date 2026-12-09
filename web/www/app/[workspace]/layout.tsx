import { cookies } from "next/headers";
import { notFound } from "next/navigation";
import { type ReactNode, Suspense } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { SidebarInset, SidebarMenu, SidebarMenuButton, SidebarProvider } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, toSignIn, workspaceBySlug } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";

import { PageSkeleton } from "./page-skeleton";
import { WorkspaceUnavailable } from "./unavailable";
import { SidebarAccount, WorkspaceHeader, WorkspaceSidebar } from "./workspace-sidebar";
import { WorkspaceSwitcher } from "./workspace-switcher";

// A workspace, at /<slug>, for people; the API knows it by its ID, which the slug is mapped to (workspaceBySlug). The
// API decides whether you're in it: no such workspace and someone else's are the same 404. Anything else that goes
// wrong is the API's, and says so: an outage is never shown as a missing workspace or a sign-out. One day a workspace
// is also <slug>.useharbinger.com: the proxy will map that host to this same path, so these pages never need to know
// which address they were reached by.
//
// Its frame is drawn at once, from the sidebar's cookie alone, never waiting on the address: the slug is handed down
// as a promise, read only inside each part's Suspense boundary, and the sidebar reads it from the router. So: the sidebar, its pages and the header.
// What needs the API (the workspace, your workspaces, who you are) streams into it, each part behind a skeleton the
// size of what replaces it, all from the same two calls, asked once (lib/api.ts). A layout stays as you move between
// a workspace's pages: only the page is asked for again (loading.tsx while it is), never the frame or its calls.
export default async function WorkspaceLayout({ children, params }: LayoutProps<"/[workspace]">) {
  const jar = await cookies();
  const slug = params.then((p) => p.workspace);
  const docs = siteUrls(loadEnvironment(process.env)).docs;
  return (
    <SidebarProvider defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}>
      <WorkspaceSidebar
        header={
          <Suspense fallback={<SidebarRowSkeleton square />}>
            <Switcher slug={slug} />
          </Suspense>
        }
        footer={
          <Suspense fallback={<SidebarRowSkeleton />}>
            <Account docs={docs} />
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
        />
        <div id="content" className="mx-auto flex w-full max-w-page flex-1 flex-col p-4 md:p-6">
          <Suspense fallback={<PageSkeleton />}>
            <Members slug={slug}>{children}</Members>
          </Suspense>
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}

// The page, for the workspace's members only: anyone else gets the same 404 as for no workspace at all, a refused
// session goes to sign in, and an outage says so where the page would be.
async function Members({ slug, children }: { slug: Promise<string>; children: ReactNode }) {
  const [user, res] = await Promise.all([currentUser(), workspaceBySlug(await slug)]);
  if (!user || res.status === 401) {
    return toSignIn();
  }
  if (res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return <WorkspaceUnavailable requestId={res.requestId} />;
  }
  return children;
}

// The sidebar's top: the workspace, and the others you can switch to. Nothing when the workspace can't be shown:
// Members says why, where the page would be.
async function Switcher({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok) {
    return null;
  }
  return <WorkspaceSwitcher current={res.data} workspaces={await myWorkspaces()} />;
}

// The workspace's name, for the header's breadcrumb.
async function WorkspaceName({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}

// The sidebar's foot: you, and your account menu.
async function Account({ docs }: { docs: string }) {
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
      <SidebarMenuButton size="lg" className="pointer-events-none" render={<div aria-hidden />}>
        <Skeleton className={square ? "size-8 rounded-lg" : "size-8 rounded-full"} />
        <span className="grid flex-1 gap-1.5">
          <Skeleton className="h-3.5 w-28" />
          <Skeleton className="h-3 w-16" />
        </span>
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
