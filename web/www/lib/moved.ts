// What www serves, and what moved to the app: signing in and up, a workspace, a person's settings, an invitation, an
// app's authorization, every signed-in page, now on a host of its own (siteUrls' app). Kept free of Next.js so node
// --test runs it as it is.

import { comingSoonRedirect } from "@harbinger/config";

import { publicPaths } from "./marketing.ts";

/**
 * Whether a path is www's own: one of its public pages (publicPaths, which its test holds to every page www has) or
 * something beneath one (a page's card), or what crawlers, browsers and the pages themselves read at the root (Next's
 * assets, the icons, robots.txt, the probes: what comingSoonRedirect never closes).
 */
export function isWwwPath(pathname: string): boolean {
  if (comingSoonRedirect(pathname) === null) {
    return true;
  }
  return publicPaths.some((page) => page !== "/" && (pathname === page || pathname.startsWith(`${page}/`)));
}

/**
 * Where a request for a page that moved to the app goes: the same path and query on the app, whose address app is
 * (https://app.useharbinger.com), so an old link, a bookmark or an email sent before the move still lands. Any path
 * that isn't www's is the app's, a workspace's (/acme) included; one the app doesn't have is its 404. Null for www's
 * own.
 */
export function movedToApp(pathname: string, search: string, app: string): string | null {
  return isWwwPath(pathname) ? null : `${app}${pathname}${search}`;
}
