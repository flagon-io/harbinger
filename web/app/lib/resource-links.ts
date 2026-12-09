// The install's resources and its status, as the server reads them for the sidebars (resources.ts says what each row
// is). Kept free of Next.js so node --test runs it as it is.

import { resourceUrl, siteUrl } from "@harbinger/config";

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
 * How the install is now, for the status row's dot. Nothing reads a status page yet, so it's unknown, and the row
 * claims nothing about the install's health. Reading one is a change to this function alone: whatever it resolves to,
 * the row draws, and a page never waits on it (the row reads it behind its own Suspense). The server asks, never the
 * browser, so no page loads anything from the status page's host.
 */
export async function installStatus(): Promise<StatusLevel> {
  return "unknown";
}
