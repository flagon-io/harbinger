import type { NextRequest } from "next/server";

import { apiFile, toSignIn, workspaceBySlug } from "@/lib/api";
import { recordsPath, reportQuery } from "@/lib/application-records";
import { isZone } from "@/lib/zoned";

// A jurisdiction's application records over a window of dates, as the API's CSV report, to download: the page's
// Download report dialog sends here (?jurisdiction=&from=&until=&tz=), the dates both included, in the browser's zone.
// The file is passed on as the API wrote it, named as it named it.
export async function GET(req: NextRequest, { params }: RouteContext<"/[workspace]/application-records/report">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return text(workspace.status === 404 ? 404 : 502, "This page isn't here.");
  }
  const q = req.nextUrl.searchParams;
  const zone = q.get("tz") ?? "UTC";
  const query = reportQuery({
    jurisdiction: (q.get("jurisdiction") ?? "").toUpperCase(),
    from: q.get("from") ?? "",
    until: q.get("until") ?? "",
    zone: isZone(zone) ? zone : "UTC",
  });
  if (!query) {
    return text(
      400,
      "That report can't be made: choose a jurisdiction, and dates with the first on or before the last.",
    );
  }
  const res = await apiFile(`${recordsPath(workspace.data.id, "report.csv")}${query}`, "text/csv");
  if (!res) {
    return text(502, "The report can't be made just now. Try again in a moment.");
  }
  if (res.status === 401) {
    return toSignIn(`/${slug}/application-records`);
  }
  if (!res.ok) {
    const message = await res
      .json()
      .then((b: { message?: string }) => b.message)
      .catch(() => undefined);
    return text(res.status === 403 || res.status === 422 ? res.status : 502, message ?? "The report can't be made.");
  }
  return new Response(res.body, {
    headers: {
      "Content-Type": res.headers.get("Content-Type") ?? "text/csv; charset=utf-8",
      "Content-Disposition": res.headers.get("Content-Disposition") ?? 'attachment; filename="application-records.csv"',
      "Cache-Control": "no-store",
    },
  });
}

function text(status: number, message: string): Response {
  return new Response(message + "\n", {
    status,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
