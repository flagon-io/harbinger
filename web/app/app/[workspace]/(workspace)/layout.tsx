import { Suspense } from "react";

import { SidebarInset } from "@harbinger/ui/components/ui/sidebar";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { workspaceBySlug } from "@/lib/api";
import { waitingForCard } from "@/lib/plans";

import { MembersOnly } from "../members-only";
import { PageSkeleton } from "../page-skeleton";
import { WorkspaceHeader } from "../workspace-sidebar";
import { PlanNotice } from "./plan-notice";

// A workspace, at /<slug>, for people; the API knows it by its ID, which the slug is mapped to (workspaceBySlug). The
// API decides whether you're in it: no such workspace and someone else's are the same 404. Anything else that goes
// wrong is the API's, and says so: an outage is never shown as a missing workspace or a sign-out. One day a workspace
// is also <slug>.useharbinger.com: the proxy will map that host to this same path, so these pages never need to know
// which address they were reached by.
//
// Beside the sidebar ([workspace]/layout.tsx's, shared with the workspace's settings): the header and the page, drawn
// at once, the workspace's name streaming into the header behind a skeleton. A layout stays as you move between a
// workspace's pages: only the page is asked for again (loading.tsx while it is), never the frame or its calls.
export default async function WorkspaceLayout({ children, params }: LayoutProps<"/[workspace]">) {
  const slug = params.then((p) => p.workspace);
  return (
    <SidebarInset>
      <WorkspaceHeader
        workspace={
          <Suspense fallback={<Skeleton className="h-4 w-32" />}>
            <WorkspaceName slug={slug} />
          </Suspense>
        }
      />
      <div id="content" className="mx-auto flex w-full max-w-page flex-1 flex-col p-4 md:p-6">
        <Suspense fallback={null}>
          <WaitingForCard slug={slug} />
        </Suspense>
        <Suspense fallback={<PageSkeleton />}>
          <MembersOnly slug={slug}>{children}</MembersOnly>
        </Suspense>
      </div>
    </SidebarInset>
  );
}

// Over every page of a workspace whose plan waits for a payment method, what that means and, for its owners, the way to
// add one. Nothing otherwise, and nothing where the install doesn't bill.
async function WaitingForCard({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  if (!res.ok || !waitingForCard(res.data.plan)) {
    return null;
  }
  return <PlanNotice slug={res.data.slug} owner={res.data.role === "owner"} />;
}

// The workspace's name, for the header's breadcrumb.
async function WorkspaceName({ slug }: { slug: Promise<string> }) {
  const res = await workspaceBySlug(await slug);
  return res.ok ? res.data.name : null;
}
