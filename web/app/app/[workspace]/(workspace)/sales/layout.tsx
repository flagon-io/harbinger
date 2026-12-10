import { notFound } from "next/navigation";

import { Toaster } from "@harbinger/ui/components/ui/toast";

import { workspaceBySlug } from "@/lib/api";
import { salesInstalled } from "@/lib/sales";

// Sales: the pipeline's board, as wide as the page, so its stages sit side by side, and the deals' pages; with toasts
// for what a change did, mounted here once. Sales is an app a workspace installs: in one without it, its pages are the
// workspace's 404.
export default async function SalesLayout({ children, params }: LayoutProps<"/[workspace]/sales">) {
  const workspace = await workspaceBySlug((await params).workspace);
  if (workspace.ok && !salesInstalled(workspace.data)) {
    notFound();
  }
  return (
    <div className="flex w-full min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
