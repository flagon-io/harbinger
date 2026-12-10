import type { NextRequest } from "next/server";

import { exportLog } from "@/app/_security-log/export";
import { workspaceBySlug } from "@/lib/api";

// The workspace's security log, as filtered, to download, for its owners: the page's Export menu links here
// (?format=json or csv). A workspace that isn't the caller's is the same 404 as one that doesn't exist, and the API
// refuses anyone but its owners.
export async function GET(req: NextRequest, { params }: RouteContext<"/[workspace]/settings/security-log/export">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return new Response("This page isn't here.\n", {
      status: workspace.status === 404 ? 404 : 502,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
  }
  return exportLog(req, `/workspaces/${workspace.data.id}/security-events`, workspace.data.slug, {
    kind: "workspace",
  });
}
