import type { NextRequest } from "next/server";

import { api, requestTime, toSignIn } from "@/lib/api";
import { signedOut } from "@/lib/result";
import {
  apiQuery,
  EXPORT_LIMIT,
  type LogOf,
  readFilter,
  type SecurityEvent,
  toCSV,
  exportName,
} from "@/lib/security-log";
import { cursorOf } from "@/lib/when";

// A log's export, for a page's export route: the newest EXPORT_LIMIT events matching the page's filter, read from the
// API a hundred at a time, as JSON (the API's events, as it gave them) or CSV (in words, as the page shows them), to
// download. The API decides who may read the log, as it does for the page: anyone else gets its answer.
export async function exportLog(req: NextRequest, path: string, of: string, log: LogOf): Promise<Response> {
  const query = Object.fromEntries(req.nextUrl.searchParams);
  const format = query.format === "csv" ? "csv" : query.format === "json" ? "json" : null;
  const { filter, problems } = readFilter(query);
  if (!format || Object.keys(problems).length > 0) {
    return text(400, "That export isn't one this page offers: choose JSON or CSV from its Export menu.");
  }
  const events: SecurityEvent[] = [];
  let cursor: string | undefined;
  do {
    const res = await api<SecurityEvent[]>("GET", path + apiQuery(filter, { cursor, limit: 100 }));
    if (signedOut(res)) {
      return toSignIn();
    }
    if (!res.ok) {
      return text(res.status === 403 || res.status === 404 ? res.status : 502, res.error.message);
    }
    events.push(...res.data);
    cursor = cursorOf(res.next);
  } while (cursor && events.length < EXPORT_LIMIT);
  const kept = events.slice(0, EXPORT_LIMIT);
  const body = format === "csv" ? toCSV(kept, log) : JSON.stringify(kept, null, 2) + "\n";
  return new Response(body, {
    headers: {
      "Content-Type": format === "csv" ? "text/csv; charset=utf-8" : "application/json; charset=utf-8",
      "Content-Disposition": `attachment; filename="${exportName(of, format, await requestTime())}"`,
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
