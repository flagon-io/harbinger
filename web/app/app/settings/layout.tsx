import type { Metadata } from "next";
import { cookies } from "next/headers";
import { Suspense } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarInset, SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";
import { siteName } from "@harbinger/ui/lib/metadata";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";

import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";
import { LAST_WORKSPACE_COOKIE } from "@/lib/last-workspace";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import { ApiUnavailableError } from "@/lib/result";

import {
  BackToWorkspaces,
  OpenWorkspace,
  SettingsAccount,
  SettingsBar,
  SettingsSidebar,
} from "./_settings/settings-sidebar";
import { StepUpProvider } from "./_settings/step-up";

// "Profile · Your settings · Harbinger": every page's title says whose it is.
export const metadata: Metadata = {
  title: { default: "Your settings", template: `%s · Your settings · ${siteName}` },
};

// Your settings: yours, across every workspace you're in, never one workspace's. Framed as a workspace is, a sidebar
// beside the page (the same shadcn sidebar, its state in the same cookie), and told apart from one wherever a
// workspace would name itself: the way back to your workspaces and then you at the sidebar's top, where a workspace's
// name would be; Your settings in the breadcrumbs and the tab's title; and over each page's title, in the brand's
// signal, that it's yours in every workspace. The pages are in groups, and a quiet way into your workspaces is at the
// sidebar's foot.
//
// The frame is drawn at once, from the address and the sidebar's cookie alone; who you are and your workspaces stream
// into it. Anyone signed out goes to sign in. Each page reads what it shows, its loading.tsx standing in while it
// does, in that page's shape: the layout never holds a page up, so a first visit sees the same, never a generic page
// that changes shape twice. The same /users/me is asked once a request (lib/api.ts). Toasts
// are mounted here, so one said as a page is left ("revoked") is still shown on the next.
export default async function SettingsLayout({ children }: LayoutProps<"/settings">) {
  const jar = await cookies();
  const docs = siteUrls(loadEnvironment(process.env)).docs;
  return (
    <ResizableSidebarProvider
      defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
      defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
      data-private
    >
      <SettingsSidebar
        back={
          <Suspense fallback={<RowSkeleton />}>
            <Back last={jar.get(LAST_WORKSPACE_COOKIE)?.value} />
          </Suspense>
        }
        header={
          <Suspense fallback={<RowSkeleton large />}>
            <Account docs={docs} />
          </Suspense>
        }
        footer={
          <Suspense fallback={<RowSkeleton />}>
            <Workspaces />
          </Suspense>
        }
      />
      <SidebarInset>
        <SettingsBar />
        <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
          <p className="mb-2 text-xs font-semibold tracking-widest text-brand uppercase">Yours, in every workspace</p>
          <Toaster>
            <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
          </Toaster>
          <Suspense fallback={null}>
            <SignedInOnly />
          </Suspense>
        </div>
      </SidebarInset>
    </ResizableSidebarProvider>
  );
}

// Anyone signed out goes to sign in, from every settings page, Appearance (which asks the API nothing) included.
// Beside the page, never around it, so the page is never held up by it: its own loading.tsx shows at once, in the
// page's shape, on a first visit as on a click.
async function SignedInOnly() {
  if (!(await currentUser())) {
    return toSignIn();
  }
  return null;
}

// The sidebar's top: you, and your account menu. Nothing while signed out: the page sends you to sign in.
async function Account({ docs }: { docs: string }) {
  const user = await currentUser();
  return user ? <SettingsAccount account={accountOf(user)} docs={docs} /> : null;
}

// The sidebar's very top: the way back to the workspace you came from (last), while you're still in it; home
// otherwise, the API unable to list them included.
async function Back({ last }: { last: string | undefined }) {
  if (!(await currentUser())) {
    return null;
  }
  return <BackToWorkspaces workspaces={await workspacesOrNone()} last={last} />;
}

// The sidebar's foot: your workspaces to open. With the API unable to list them, still the way to make one.
async function Workspaces() {
  if (!(await currentUser())) {
    return null;
  }
  return <OpenWorkspace workspaces={await workspacesOrNone()} />;
}

// Your workspaces, or none while the API can't list them.
async function workspacesOrNone(): Promise<Awaited<ReturnType<typeof myWorkspaces>>> {
  try {
    return await myWorkspaces();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    return [];
  }
}

// A row of the sidebar while it loads, the size it will be, open or collapsed to its icon: large for you, with your
// avatar; the way back's or the foot's otherwise.
function RowSkeleton({ large = false }: { large?: boolean }) {
  return (
    <SidebarMenu>
      <SidebarMenuButton
        size={large ? "lg" : "default"}
        className={large ? "pointer-events-none" : "pointer-events-none max-md:h-11"}
        render={<div aria-hidden />}
      >
        <Skeleton className={large ? "size-8 rounded-full" : "size-4 rounded-sm"} />
        {large ? (
          <span className="grid flex-1 gap-1.5">
            <Skeleton className="h-3.5 w-28" />
            <Skeleton className="h-3 w-36" />
          </span>
        ) : (
          <Skeleton className="h-3.5 w-28" />
        )}
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
