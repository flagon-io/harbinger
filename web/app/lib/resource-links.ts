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
 * How the install is now, for the status row's dot, from the status page's summary (STATUS_SUMMARY_URL), in any of
 * the shapes summaryFormats reads. Unknown, claiming nothing, where there's no summary, or it can't be read in time
 * or isn't a shape it knows. The server asks, never the browser, so no page loads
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

/**
 * One shape a status summary takes, read as one level: the level where the body is this shape, unknown where it is
 * but says something this shape doesn't, and null where it isn't this shape at all, so the next is tried. Each is
 * pure, and named by the shape it reads.
 */
export type SummaryFormat = { shape: string; level: (body: unknown) => StatusLevel | null };

/**
 * The shapes a summary may take, tried in order: a list of checks, then a page status with an indicator, then a page
 * with an overall state, then a single overall status. The first to recognize the body says its level; none
 * recognizing it is unknown. Reading another status page's summary is one more entry here.
 */
export const summaryFormats: readonly SummaryFormat[] = [
  {
    // [{ "status": "up" | "degraded" | "down", ... }, ...]: any check down is an outage, else any degraded degraded.
    shape: "a list of checks",
    level(body) {
      if (!Array.isArray(body) || body.length === 0 || !body.every((c) => typeof field(c, "status") === "string")) {
        return null;
      }
      const states = body.map((check) => word(field(check, "status")));
      if (!states.every((state) => state === "up" || state === "degraded" || state === "down")) {
        return "unknown";
      }
      if (states.includes("down")) {
        return "outage";
      }
      return states.includes("degraded") ? "degraded" : "operational";
    },
  },
  {
    // { "status": { "indicator": "none" | "minor" | "major" | "critical", ... }, "page": { ... } }
    shape: "a page status with an indicator",
    level(body) {
      const indicator = field(field(body, "status"), "indicator");
      return typeof indicator === "string" ? lookup(indicators, indicator) : null;
    },
  },
  {
    // { "page": { "status": "UP" | "HASISSUES" | "UNDERMAINTENANCE", ... } }
    shape: "a page with an overall state",
    level(body) {
      const state = field(field(body, "page"), "status");
      return typeof state === "string" ? lookup(pageStates, state) : null;
    },
  },
  {
    // { "status": "up" | "operational" | "degraded" | "down" | "outage" }
    shape: "a single overall status",
    level(body) {
      const status = field(body, "status");
      return typeof status === "string" ? lookup(overallStates, status) : null;
    },
  },
];

const indicators: Record<string, StatusLevel> = {
  none: "operational",
  minor: "degraded",
  major: "outage",
  critical: "outage",
};

// Maintenance is degraded: the install is up, but not all of it may be.
const pageStates: Record<string, StatusLevel> = {
  up: "operational",
  hasissues: "degraded",
  undermaintenance: "degraded",
};

const overallStates: Record<string, StatusLevel> = {
  up: "operational",
  operational: "operational",
  degraded: "degraded",
  down: "outage",
  outage: "outage",
};

// A field of a JSON object, or undefined where the body isn't one (a list, a string, null).
function field(body: unknown, name: string): unknown {
  return typeof body === "object" && body !== null && !Array.isArray(body)
    ? (body as Record<string, unknown>)[name]
    : undefined;
}

// A state as a word: its case and the space around it don't matter.
function word(state: unknown): string {
  return typeof state === "string" ? state.trim().toLowerCase() : "";
}

// A state's level, unknown for a state the shape doesn't have; only the table's own words count, never an object's
// built-ins (a state of "constructor" is no state).
function lookup(table: Record<string, StatusLevel>, state: string): StatusLevel {
  const key = word(state);
  return Object.hasOwn(table, key) ? table[key] : "unknown";
}

/** A summary as one level: the first of summaryFormats to recognize it says it, and unknown if none does. */
export function summaryLevel(summary: unknown): StatusLevel {
  for (const format of summaryFormats) {
    const level = format.level(summary);
    if (level !== null) {
      return level;
    }
  }
  return "unknown";
}
