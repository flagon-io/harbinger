import { cookies } from "next/headers";
import { type ReactNode, Suspense } from "react";

import { siteUrl } from "@harbinger/config";
import { ResizableSidebarProvider } from "@harbinger/ui/components/resizable-sidebar";
import { SidebarInset, SidebarMenu, SidebarMenuButton } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";
import { parseSidebarWidth, SIDEBAR_WIDTH_COOKIE } from "@harbinger/ui/lib/sidebar-width";

import { SidebarAccount } from "@/app/[workspace]/workspace-sidebar";
import { StepUpProvider } from "@/app/(account)/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { currentUser, workspaceBySlug } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";
import {
  BackToWorkspace,
  BillingNav,
  WorkspaceSettingsBar,
  WorkspaceSettingsSidebar,
} from "./_settings/workspace-settings-sidebar";

// A workspace's settings, at /<slug>/settings: the workspace's, for its members, never anyone's own (those are at
// /settings). Framed as your settings are, a sidebar of its own beside the page in place of the workspace's (the same
// shadcn sidebar, its state in the same cookie), with the way back to the workspace at its top and you at its foot.
// The frame is drawn at once; the workspace and who you are stream into it. Each page turns away anyone who isn't a
// member with the workspace's 404 (MembersOnly), inside the page, so its own loading.tsx is what shows while that's
// asked, never a generic page that changes shape twice. Toasts and confirming it's you are mounted here, once.
export default async function WorkspaceSettingsLayout({ children, params }: LayoutProps<"/[workspace]/settings">) {
  const jar = await cookies();
  const slug = params.then((p) => p.workspace);
  const docs = siteUrl(process.env, "docs");
  return (
    <ResizableSidebarProvider
      defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}
      defaultWidth={parseSidebarWidth(jar.get(SIDEBAR_WIDTH_COOKIE)?.value)}
      data-private
    >
      <WorkspaceSettingsSidebar
        header={<BackToWorkspace name={<WorkspaceName slug={slug} fallback={<Skeleton className="h-3.5 w-28" />} />} />}
        footer={
          <Suspense fallback={<AccountSkeleton />}>
            <Account docs={docs} />
          </Suspense>
        }
        billing={
          <Suspense fallback={null}>
            <Billing slug={slug} />
          </Suspense>
        }
      />
      <SidebarInset>
        <WorkspaceSettingsBar workspace={<WorkspaceName slug={slug} fallback={<Skeleton className="h-4 w-32" />} />} />
        <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
          <Toaster>
            <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
          </Toaster>
        </div>
      </SidebarInset>
    </ResizableSidebarProvider>
  );
}

// The workspace's name, streamed into the frame wherever it's shown.
function WorkspaceName({ slug, fallback }: { slug: Promise<string>; fallback: ReactNode }) {
  return (
    <Suspense fallback={fallback}>
      <Name slug={slug} />
    </Suspense>
  );
}

async function Name({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}

// The Billing group, where the install bills its workspaces: there, every workspace has a plan.
async function Billing({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok && res.data.plan ? <BillingNav /> : null;
}

async function Account({ docs }: { docs: string | null }) {
  const user = await currentUser();
  return user ? <SidebarAccount account={accountOf(user)} docs={docs} /> : null;
}

function AccountSkeleton() {
  return (
    <SidebarMenu>
      <SidebarMenuButton size="lg" className="pointer-events-none" render={<div aria-hidden />}>
        <Skeleton className="size-8 rounded-full" />
        <span className="grid flex-1 gap-1.5">
          <Skeleton className="h-3.5 w-28" />
          <Skeleton className="h-3 w-16" />
        </span>
      </SidebarMenuButton>
    </SidebarMenu>
  );
}
