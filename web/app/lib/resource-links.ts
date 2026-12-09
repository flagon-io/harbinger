// The install's resources and its status, as the server reads them for the sidebars (resources.ts says what each row
// is). Kept free of Next.js so node --test runs it as it is.

import { resourceUrl, siteUrl, statusSummaryUrl } from "@harbinger/config";

import type { ResourceLinks, StatusLevel } from "./resources.ts";

/** The install's resources, from its settings, checked as the app starts (instrumentation-node.ts). */
export function resourceLinks(env: Record<string, string | undefined>): ResourceLinks {
  return {
    docs: siteUrl(env, "docs"),
    status: resourceUrl(env, "status"),
    support: resourceUrl(env, "support"),
  };
}

/**
 * How the install is now, for the status row's dot, from the status page's summary (STATUS_SUMMARY_URL): every check
 * up is operational, any down an outage, and any degraded otherwise degraded. Unknown, claiming nothing, where there's
 * no summary, or it can't be read in time or makes no sense. The server asks, never the browser, so no page loads
 * anything from the status page's host, and a page never waits on it (the row reads it behind its own Suspense). An
 * answer is kept for a minute, as the checks behind it run every few.
 */
export async function installStatus(
  env: Record<string, string | undefined> = process.env,
  fetcher: typeof fetch = fetch,
  now: number = Date.now(),
): Promise<StatusLevel> {
  const url = statusSummaryUrl(env);
  if (!url) {
    return "unknown";
  }
  const kept = cache.get(url);
  if (kept && now - kept.at < keepFor) {
    return kept.level;
  }
  const level = await readSummary(url, fetcher);
  cache.set(url, { level, at: now });
  return level;
}

/** How long an answer is kept, and how long a read may take before the dot gives up on it. */
const keepFor = 60_000;
const waitFor = 2_000;

const cache = new Map<string, { level: StatusLevel; at: number }>();

async function readSummary(url: string, fetcher: typeof fetch): Promise<StatusLevel> {
  try {
    const res = await fetcher(url, { signal: AbortSignal.timeout(waitFor), headers: { accept: "application/json" } });
    return res.ok ? summaryLevel(await res.json()) : "unknown";
  } catch {
    return "unknown";
  }
}

/** A summary's checks, as one level: see installStatus. Anything that isn't a list of checks with a status is unknown. */
export function summaryLevel(summary: unknown): StatusLevel {
  if (!Array.isArray(summary) || summary.length === 0) {
    return "unknown";
  }
  const states = summary.map((check: unknown) =>
    typeof check === "object" && check !== null ? (check as { status?: unknown }).status : undefined,
  );
  if (!states.every((state) => state === "up" || state === "degraded" || state === "down")) {
    return "unknown";
  }
  if (states.includes("down")) {
    return "outage";
  }
  return states.includes("degraded") ? "degraded" : "operational";
}
