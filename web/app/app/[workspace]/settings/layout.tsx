import { Suspense } from "react";

import { SidebarInset } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Toaster } from "@harbinger/ui/components/ui/toast";

import { StepUpProvider } from "@/app/(account)/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { currentUser, workspaceBySlug } from "@/lib/api";

import { WorkspaceSettingsBar } from "./_settings/workspace-settings-sidebar";

// A workspace's settings, at /<slug>/settings: the workspace's, for its members, never anyone's own (those are at
// /settings). In the workspace's frame ([workspace]/layout.tsx), whose sidebar shows the settings' pages here in
// place of the workspace's, with the way back to the workspace at its top and its foot, you included, as it was. This
// layout is what's beside it: the header and the page. Each page turns away anyone who isn't a member with the
// workspace's 404 (MembersOnly), inside the page, so its own loading.tsx is what shows while that's asked, never a
// generic page that changes shape twice. Toasts and confirming it's you are mounted here, once.
export default async function WorkspaceSettingsLayout({ children, params }: LayoutProps<"/[workspace]/settings">) {
  const slug = params.then((p) => p.workspace);
  return (
    <SidebarInset>
      <WorkspaceSettingsBar
        workspace={
          <Suspense fallback={<Skeleton className="h-4 w-32" />}>
            <WorkspaceName slug={slug} />
          </Suspense>
        }
      />
      <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
        <Toaster>
          <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
        </Toaster>
      </div>
    </SidebarInset>
  );
}

// The workspace's name, for the header's breadcrumb.
async function WorkspaceName({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}
