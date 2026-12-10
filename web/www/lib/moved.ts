// What www serves, and what's the app's: signing in and up, a workspace, a person's settings, an invitation, an app's
// authorization, every signed-in page, on a host of its own (siteUrls' app). Kept free of Next.js so node
// --test runs it as it is.

import { comingSoonRedirect } from "@harbinger/config";

import { publicPaths } from "./marketing.ts";

/**
 * www's files that aren't pages, closed while it's coming soon as its pages are: llms.txt, for agents (app/llms.txt).
 */
export const wwwFiles: readonly string[] = ["/llms.txt"];

/**
 * Whether a path is www's own: one of its public pages (publicPaths, which its test holds to every page www has) or
 * something beneath one (a page's card), or what crawlers, browsers and the pages themselves read at the root (Next's
 * assets, the icons, robots.txt, the probes: what comingSoonRedirect never closes), or one of its files (wwwFiles).
 */
export function isWwwPath(pathname: string): boolean {
  if (comingSoonRedirect(pathname) === null || wwwFiles.includes(pathname)) {
    return true;
  }
  return publicPaths.some((page) => page !== "/" && (pathname === page || pathname.startsWith(`${page}/`)));
}

/**
 * Where a request for a page that's the app's goes: the same path and query on the app, whose address app is
 * (https://app.useharbinger.com), so a link, a bookmark or an email with www's address for it still lands. Any path
 * that isn't www's is the app's, a workspace's (/acme) included; one the app doesn't have is its 404. Null for www's
 * own.
 */
export function movedToApp(pathname: string, search: string, app: string): string | null {
  return isWwwPath(pathname) ? null : `${app}${pathname}${search}`;
}
