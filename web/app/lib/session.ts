// What the app knows about a session without asking the API: the cookie it's kept in, and where a signed-in person
// lands. Kept free of Next.js so node --test runs it as it is.

import { WORKSPACE_PICKER } from "./last-workspace.ts";

/**
 * The cookie holding the session's token. __Host- makes the browser refuse it unless it's Secure, on this host alone
 * and for every path, so no subdomain can set or read it. Browsers count localhost as secure, so it works locally too.
 */
export const SESSION_COOKIE = "__Host-session";

/**
 * How long a session lasts unused, in seconds: 14 days, as the API's do. Each use moves the API's end of it on, so the
 * cookie's is moved on with it (refreshesSession), and someone using the site over days is never signed out by their
 * browser. The API is the authority: it also ends every session 90 days after sign-in, which the cookie may outlive by
 * a little, and a session it refuses is cleared (SESSION_REFUSED_PATH).
 */
export const SESSION_IDLE = 14 * 24 * 60 * 60;

/** How long a session lasts at most, however much it's used, in seconds: 90 days from its sign-in, as the API's do. */
export const SESSION_LIFETIME = 90 * 24 * 60 * 60;

/**
 * The cookie's attributes: never readable by the page's scripts, sent on top-level navigations from elsewhere, and
 * kept for as long as a session lasts unused.
 */
export function sessionCookie() {
  return {
    httpOnly: true,
    secure: true,
    sameSite: "lax" as const,
    path: "/",
    maxAge: SESSION_IDLE,
  };
}

/** The same cookie's attributes for ending it: the browser drops it at once. */
export function endedSessionCookie() {
  return { ...sessionCookie(), maxAge: 0 };
}

/**
 * Where a page sends someone whose session the API refused (401): it checks the refusal for itself, clears the cookie
 * and goes on to sign-in, so a dead cookie is neither kept alive nor sent again. Never an error page or a loop.
 */
export const SESSION_REFUSED_PATH = "/login/expired";

// Paths that are never a page someone's using: Next's own files, the sign-in pages (where a session starts or is
// cleared, single sign-on's among them), probes and icons. Files (a last segment with an extension: robots.txt, the manifest) are told apart below.
const notPages = /^\/(?:_next|login|signup|sso|livez|readyz|icons|apple-icon|icon|\.well-known)(?:[/.]|$)/;

/**
 * Whether a request is someone using the site with their session, so its cookie's lifetime is moved on: a GET for a
 * page, full load or client navigation alike, with the cookie. Never the browser's speculative loads, an asset, a
 * probe or a sign-in page: none of those is someone at work. The router's own prefetches can't be told apart (Next
 * takes its router's headers off a request before the proxy sees it), and count: one is made only from a page that's
 * open, in use, and it ends no session sooner, only moves the cookie on as the click after it would.
 */
export function refreshesSession(request: {
  method: string;
  pathname: string;
  headers: Pick<Headers, "get">;
  hasSession: boolean;
}): boolean {
  if (!request.hasSession || request.method !== "GET") {
    return false;
  }
  const { headers, pathname } = request;
  if (/prefetch/i.test(headers.get("sec-purpose") ?? "") || /prefetch/i.test(headers.get("purpose") ?? "")) {
    return false;
  }
  const last = pathname.slice(pathname.lastIndexOf("/") + 1);
  return !notPages.test(pathname) && !last.includes(".");
}

/**
 * What the proxy does with the signed-in hint (its cookie, in @harbinger/config), for www to offer "Open app": set
 * it while there's a session, moved on with the session's cookie, and end it once there's none. The hint grants
 * nothing, so it follows the cookie alone, never the API's word: someone with a session the API has ended keeps it
 * until the app clears that session, and www shows them a link the app answers by asking them to sign in.
 */
export function signedInHint(request: {
  hasSession: boolean;
  hinted: boolean;
  refreshes: boolean;
}): "set" | "end" | null {
  if (!request.hasSession) {
    return request.hinted ? "end" : null;
  }
  return !request.hinted || request.refreshes ? "set" : null;
}

/**
 * Where the proxy sends the app's home (/), before anything is drawn (app/home/route.ts): it answers with a redirect to
 * where someone lands (landing), or signing in, so / is never a page of its own. Never seen in the address bar:
 * the proxy rewrites to it. A reserved slug, so no workspace can shadow it.
 */
export const HOME_PATH = "/home";

/**
 * A link's prefetch: never home's (/), which is only ever a redirect, decided by asking the API who you are and listing
 * your workspaces (HOME_PATH). Prefetched, every page with a link home in view, a header's mark included, asked both
 * for a page that's never drawn. Every other link is Next.js's to prefetch (undefined, its default).
 */
export function linkPrefetch(href: string): false | undefined {
  return href === "/" ? false : undefined;
}

/** Whether the proxy hands a request to HOME_PATH: a page load of / (GET or HEAD), signed in or not. */
export function landsHome(request: { method: string; pathname: string }): boolean {
  return request.pathname === "/" && (request.method === "GET" || request.method === "HEAD");
}

/**
 * Where someone lands once signed in: making a workspace when they're in none; their workspace when they're in one;
 * choosing one when they're in several. Where the install runs a single workspace (single), straight to it: there's no
 * other to choose.
 */
export function landing(workspaces: readonly { slug: string }[], single = false): string {
  if (workspaces.length === 0) {
    return "/new";
  }
  return single || workspaces.length === 1 ? `/${workspaces[0].slug}` : WORKSPACE_PICKER;
}

/** A slug suggested from a workspace's name: lowercase letters, digits and single hyphens, at most 40. */
export function slugFrom(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 40)
    .replace(/^-+|-+$/g, "");
}

/** The API's error, as the app shows it: the message, and each field's first problem. */
export type ApiError = { message: string; errors?: Record<string, string[]> };

export function fieldErrors(error: ApiError): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [field, messages] of Object.entries(error.errors ?? {})) {
    if (messages.length > 0) {
      out[field] = messages[0];
    }
  }
  return out;
}
