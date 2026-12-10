import { notFound } from "next/navigation";

import { Toaster } from "@harbinger/ui/components/ui/toast";

import { availableApps, workspaceBySlug } from "@/lib/api";
import { installedSlugs } from "@/lib/apps";
import { SALES_APP } from "@/lib/sales-app";

// Sales: the pipeline's board, as wide as the page, so its stages sit side by side, and the deals' pages; with toasts
// for what a change did, mounted here once. Sales is the Pipeline app, which a workspace installs: in one without it,
// its pages are the workspace's 404. When the workspace's apps can't be loaded, its pages say what the API answers.
export default async function SalesLayout({ children, params }: LayoutProps<"/[workspace]/sales">) {
  const workspace = await workspaceBySlug((await params).workspace);
  if (workspace.ok) {
    const apps = await availableApps(workspace.data.id);
    if (apps.ok && !installedSlugs(apps.data).includes(SALES_APP)) {
      notFound();
    }
  }
  return (
    <div className="flex w-full min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
