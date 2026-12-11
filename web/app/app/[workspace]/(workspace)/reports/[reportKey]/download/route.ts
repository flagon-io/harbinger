import type { NextRequest } from "next/server";

import { apiDownload, toSignIn, workspaceBySlug } from "@/lib/api";
import { isReportKey, reportQuery, reportSearch, reportsPath } from "@/lib/reports";

// A report's rows as CSV, for its page's Download link: the same query the page drew (its range, grouping and
// filters), asked of the API (GET .../reports/{key}/report.csv), whose answer is passed on as it comes, to be saved
// under the report's name and range. The API decides who may read it, as it does for the page: anyone else gets its
// answer. A workspace that isn't the caller's, or a key that isn't a report's, is the same 404 as one that isn't there.
export async function GET(req: NextRequest, { params }: RouteContext<"/[workspace]/reports/[reportKey]/download">) {
  const { workspace: slug, reportKey } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok || !isReportKey(reportKey)) {
    return text(!workspace.ok && workspace.status !== 404 ? 502 : 404, "This page isn't here.");
  }
  const query = reportQuery(Object.fromEntries(req.nextUrl.searchParams));
  const res = await apiDownload(
    `${reportsPath(workspace.data.id, reportKey)}/report.csv${reportSearch(query)}`,
    "text/csv",
  );
  if (!res) {
    return text(502, "We couldn't reach Harbinger just now. Try again in a moment.");
  }
  if (res.status === 401) {
    return toSignIn();
  }
  if (!res.ok) {
    return text(
      res.status === 403 || res.status === 404 || res.status === 422 ? res.status : 502,
      "The report couldn't be downloaded.",
    );
  }
  const range = [query.from, query.to].filter(Boolean).join("-to-");
  const name = `${reportKey}${range ? `-${range}` : ""}.csv`;
  return new Response(res.body, {
    headers: {
      "Content-Type": "text/csv; charset=utf-8",
      "Content-Disposition": `attachment; filename="${name}"`,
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
