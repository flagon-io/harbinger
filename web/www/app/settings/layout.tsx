import { cookies } from "next/headers";
import { Suspense } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarInset, SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";

import { accountOf } from "@/lib/account";
import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import { ApiUnavailableError } from "@/lib/result";

import { OpenWorkspace, SettingsAccount, SettingsBar, SettingsSidebar } from "./_settings/settings-sidebar";
import { StepUpProvider } from "./_settings/step-up";

// Your settings: yours, across every workspace you're in, never one workspace's. Framed as a workspace is, a sidebar
// beside the page (the same shadcn sidebar, its state in the same cookie), with you at its top, the pages in groups,
// and a quiet way into your workspaces at its foot.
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

// The sidebar's foot: your workspaces to open. With the API unable to list them, still the way to make one.
async function Workspaces() {
  if (!(await currentUser())) {
    return null;
  }
  let workspaces: Awaited<ReturnType<typeof myWorkspaces>> = [];
  try {
    workspaces = await myWorkspaces();
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
  }
  return <OpenWorkspace workspaces={workspaces} />;
}

// A row of the sidebar while it loads, the size it will be, open or collapsed to its icon: large for you, with your
// avatar; the foot's row otherwise.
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
