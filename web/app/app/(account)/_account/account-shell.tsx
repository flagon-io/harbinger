import { cookies } from "next/headers";
import { type ReactNode, Suspense } from "react";

import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarInset, SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { AccountButton, AccountButtonSkeleton } from "@/app/_shell/account-menu";
import { HomeCrumb } from "@/app/_shell/home-crumb";
import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, toSignIn, type Workspace } from "@/lib/api";
import { LAST_WORKSPACE_COOKIE } from "@/lib/last-workspace";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import { installStatus, resourceLinks } from "@/lib/resource-links";
import { ApiUnavailableError } from "@/lib/result";
import { singleWorkspace } from "@/lib/workspace-mode";

import {
  BackToWorkspaces,
  OpenWorkspace,
  SettingsBar,
  SettingsHome,
  SettingsSidebar,
} from "../settings/_settings/settings-sidebar";

// Your account's frame: the signed-in pages that are yours, in no workspace, so wherever you are you can reach what's
// yours: your settings and an invitation to you (making a workspace, /new, is a focused page of its own). Framed as a
// workspace is, a sidebar beside the page (the same shadcn sidebar, its state in the same cookies, so moving between
// this frame and a workspace's keeps it as it was), and told apart from one wherever a workspace would name itself:
// the way back to your workspaces at the sidebar's top, where a workspace's name would be; Your settings in the
// breadcrumbs. The sidebar holds only what's yours, never a workspace's, and a quiet way into your workspaces at its
// foot. Your account menu is at the end of the page's header, as on every signed-in page.
//
// The frame is drawn at once, from the address and the sidebar's cookies alone; who you are and your workspaces stream
// into it. Anyone signed out goes to sign in. Each page reads what it shows, its loading.tsx standing in while it
// does, in that page's shape: the frame never holds a page up. The same /users/me is asked once a request
// (lib/api.ts). Toasts are mounted here, so one said as a page is left ("revoked") is still shown on the next.
export async function AccountShell({ children }: { children: ReactNode }) {
  const jar = await cookies();
  const resources = resourceLinks(process.env);
  const docs = resources.docs;
  const single = singleWorkspace();
  return (
    <ResizableSidebarProvider
      defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
      defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
    >
      <SettingsSidebar
        resources={resources}
        status={installStatus()}
        single={single}
        back={
          <Suspense fallback={<RowSkeleton />}>
            <Back last={jar.get(LAST_WORKSPACE_COOKIE)?.value} single={single} />
          </Suspense>
        }
        footer={
          <Suspense fallback={<RowSkeleton />}>
            <Workspaces single={single} />
          </Suspense>
        }
      />
      <SidebarInset className="min-w-0">
        <SettingsBar
          single={single}
          home={
            <Suspense fallback={<HomeCrumb />}>
              <Home last={jar.get(LAST_WORKSPACE_COOKIE)?.value} single={single} />
            </Suspense>
          }
          account={
            <Suspense fallback={<AccountButtonSkeleton />}>
              <Account docs={docs} />
            </Suspense>
          }
        />
        <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
          <Toaster>{children}</Toaster>
          <Suspense fallback={null}>
            <SignedInOnly />
          </Suspense>
        </div>
      </SidebarInset>
    </ResizableSidebarProvider>
  );
}

// Anyone signed out goes to sign in, from every page in the frame, Appearance (which asks the API nothing) included.
// Beside the page, never around it, so the page is never held up by it: its own loading.tsx shows at once, in the
// page's shape, on a first visit as on a click.
async function SignedInOnly() {
  if (!(await currentUser())) {
    return toSignIn();
  }
  return null;
}

// The header's end: your account menu. Nothing while signed out: the page sends you to sign in.
async function Account({ docs }: { docs: string | null }) {
  const user = await currentUser();
  return user ? <AccountButton account={accountOf(user)} docs={docs} /> : null;
}

// The sidebar's very top: the way back to the workspace you came from (last), while you're still in it; making one
// when you're in none; home otherwise, the API unable to list them included.
async function Back({ last, single }: { last: string | undefined; single: boolean }) {
  if (!(await currentUser())) {
    return null;
  }
  return <BackToWorkspaces workspaces={await workspacesOrUnknown()} last={last} single={single} />;
}

// The header's mark: home to the workspace you came from, as the way back goes; to / while signed out.
async function Home({ last, single }: { last: string | undefined; single: boolean }) {
  if (!(await currentUser())) {
    return <HomeCrumb />;
  }
  return <SettingsHome workspaces={await workspacesOrUnknown()} last={last} single={single} />;
}

// The sidebar's foot: your workspaces to open. None when you're in none, or the API can't list them: making one is
// in the nav.
async function Workspaces({ single }: { single: boolean }) {
  if (!(await currentUser())) {
    return null;
  }
  return <OpenWorkspace workspaces={(await workspacesOrUnknown()) ?? []} single={single} />;
}

// Your workspaces, or null while the API can't list them: not knowing is never taken for having none.
async function workspacesOrUnknown(): Promise<Workspace[] | null> {
  try {
    return await myWorkspaces();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    return null;
  }
}

// A row of the sidebar while it loads, the size it will be, open or collapsed to its icon: the way back's or the
// foot's.
function RowSkeleton() {
  return (
    <SidebarMenu>
      <SidebarMenuButton size="default" className={`pointer-events-none ${tapHeight}`} render={<div aria-hidden />}>
        <Skeleton className="size-4 rounded-sm" />
        <Skeleton className="h-3.5 w-28" />
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
