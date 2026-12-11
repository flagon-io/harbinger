// What www serves, and what's the app's: signing in and up, a person's settings, an invitation, an app's authorization,
// on a host of its own (siteUrls' app). Kept free of Next.js so node --test runs it as it is.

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
 * The app's own addresses, as www sends them on: each the path itself and everything beneath it, or, ending in a slash,
 * only what's beneath it (the app has an app's install page, /apps/<app>/install, but no /apps). Its test holds the
 * list to the app's top-level routes, so a page added there is sent on from here too.
 */
export const appPaths: readonly string[] = [
  "/apps/",
  "/connections/",
  "/home",
  "/invitations/",
  "/login",
  "/map/",
  "/new",
  "/oauth/",
  "/quote/",
  "/settings",
  "/signup",
  "/sso",
  "/workspaces",
];

/** Whether a path is one of the app's (appPaths). */
export function isAppPath(pathname: string): boolean {
  return appPaths.some((p) =>
    p.endsWith("/")
      ? pathname.startsWith(p) && pathname.length > p.length
      : pathname === p || pathname.startsWith(`${p}/`),
  );
}

/**
 * Where a request for a page that's the app's goes: the same path and query on the app, whose address app is
 * (https://app.useharbinger.com), so a link, a bookmark or an email with www's address for it still lands. Only the
 * app's own addresses (appPaths) go: any other path is www's, and one it doesn't have is its own 404. Null for those.
 */
export function movedToApp(pathname: string, search: string, app: string): string | null {
  return isWwwPath(pathname) || !isAppPath(pathname) ? null : `${app}${pathname}${search}`;
}
