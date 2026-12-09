import { cookies } from "next/headers";
import { type ReactNode, Suspense } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { SidebarInset, SidebarMenu, SidebarMenuButton, SidebarProvider } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";

import { SidebarAccount } from "@/app/[workspace]/workspace-sidebar";
import { SectionSkeleton, SettingsSkeleton } from "@/app/settings/_settings/settings-header";
import { StepUpProvider } from "@/app/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { currentUser, workspaceBySlug } from "@/lib/api";
import { SIDEBAR_COOKIE, sidebarOpen } from "@/lib/nav";

import { MembersOnly } from "../members-only";
import {
  BackToWorkspace,
  WorkspaceSettingsBar,
  WorkspaceSettingsSidebar,
} from "./_settings/workspace-settings-sidebar";

// A workspace's settings, at /<slug>/settings: the workspace's, for its members, never anyone's own (those are at
// /settings). Framed as your settings are, a sidebar of its own beside the page in place of the workspace's (the same
// shadcn sidebar, its state in the same cookie), with the way back to the workspace at its top and you at its foot.
// The frame is drawn at once; the workspace and who you are stream into it, and the page behind a skeleton. Anyone
// who isn't a member gets the workspace's 404 (MembersOnly). Toasts and confirming it's you are mounted here, once.
export default async function WorkspaceSettingsLayout({ children, params }: LayoutProps<"/[workspace]/settings">) {
  const jar = await cookies();
  const slug = params.then((p) => p.workspace);
  const docs = siteUrls(loadEnvironment(process.env)).docs;
  return (
    <SidebarProvider defaultOpen={sidebarOpen(jar.get(SIDEBAR_COOKIE)?.value)}>
      <WorkspaceSettingsSidebar
        header={<BackToWorkspace name={<WorkspaceName slug={slug} fallback={<Skeleton className="h-3.5 w-28" />} />} />}
        footer={
          <Suspense fallback={<AccountSkeleton />}>
            <Account docs={docs} />
          </Suspense>
        }
      />
      <SidebarInset>
        <WorkspaceSettingsBar workspace={<WorkspaceName slug={slug} fallback={<Skeleton className="h-4 w-32" />} />} />
        <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
          <Suspense
            fallback={
              <SettingsSkeleton>
                <SectionSkeleton />
              </SettingsSkeleton>
            }
          >
            <MembersOnly slug={slug}>
              <SignedIn>{children}</SignedIn>
            </MembersOnly>
          </Suspense>
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}

// Who's signed in, for the dialog confirming it's them (deleting the workspace asks for a recent sign-in).
async function SignedIn({ children }: { children: ReactNode }) {
  const user = await currentUser();
  if (!user) {
    return null; // MembersOnly has sent them to sign in
  }
  return (
    <Toaster>
      <StepUpProvider account={accountOf(user)}>{children}</StepUpProvider>
    </Toaster>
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

async function Account({ docs }: { docs: string }) {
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
