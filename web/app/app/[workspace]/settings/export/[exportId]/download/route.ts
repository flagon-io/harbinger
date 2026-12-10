import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { exportPageHref, exportsPath, type ExportDownload, isExportId } from "@/lib/workspace-exports";

// A ready export, to download, for the workspace's owners: the page's Download links here, and each press asks the
// API for a fresh link to the archive (POST .../downloads), which works for a few minutes, then sends the browser on
// to it (303), so a link copied from the page never goes stale. The archive comes straight from where it's kept, never
// through the app. An export that can't be downloaded (not ready, or past its time) goes back to the page, which says
// why. A workspace that isn't the caller's, or an ID that isn't an export's, is the same 404 as one that doesn't exist.
export async function GET(_req: Request, { params }: RouteContext<"/[workspace]/settings/export/[exportId]/download">) {
  const { workspace: slug, exportId } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok || !isExportId(exportId)) {
    return text(!workspace.ok && workspace.status !== 404 ? 502 : 404, "This page isn't here.");
  }
  const res = await api<ExportDownload>("POST", `${exportsPath(workspace.data.id, exportId)}/downloads`);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.ok && res.data.url) {
    return new Response(null, { status: 303, headers: { Location: res.data.url, "Cache-Control": "no-store" } });
  }
  if (!res.ok && (res.status === 404 || res.status === 403)) {
    return text(res.status, res.error.message);
  }
  const problem = res.status === 409 ? "expired" : "failed";
  return new Response(null, {
    status: 303,
    headers: { Location: `${exportPageHref(workspace.data.slug)}?download=${problem}`, "Cache-Control": "no-store" },
  });
}

function text(status: number, message: string): Response {
  return new Response(message + "\n", {
    status,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
