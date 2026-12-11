import { NextResponse, type NextRequest } from "next/server";
import {
  appComingSoon,
  appComingSoonRedirect,
  contentSecurityPolicy,
  cookieDomain,
  createNonce,
  createRequestId,
  loadEnvironment,
  nonceHeader,
  ownUrl,
  requestIdHeader,
  responseHeaders,
  signedInHintCookie,
  signedInHintName,
  signedInHintValue,
  siteUrl,
  userContentOrigins,
} from "@harbinger/config";
import {
  analyticsSettings,
  globalPrivacyControl,
  ingestHeaders,
  ingestTarget,
  trailingSlashRedirect,
} from "@harbinger/config/analytics";
import { clientSource, internalToken, originLock, originRefusal } from "@harbinger/config/origin";

import { apiOrigin } from "./lib/api-origin";
import { forwardedClient } from "./lib/client-ip";
import {
  HOME_PATH,
  SESSION_COOKIE,
  SESSION_IDLE,
  landsHome,
  refreshesSession,
  sessionCookie,
  signedInHint,
} from "./lib/session";
import { settingsLanding } from "./lib/settings-nav";
import { movedFromSettings, pageLoad, workspaceAt, workspaceThere } from "./lib/workspaces";

// Every response carries the headers for this environment: noindex everywhere but production, and a
// Content-Security-Policy with a nonce of its own, allowing people's pictures and their uploads from where they're kept
// (userContentOrigins). The page is handed the nonce and the policy on the request: Next puts the nonce on its scripts,
// and the root layout on ours. A path ending in a slash redirects to the path without it (Next's own redirect is off,
// for /ingest), a workspace's members and invitations from their addresses under its settings to the workspace's
// own (movedFromSettings), and an area of settings' own address to its first page (settingsLanding: /settings to
// /settings/profile, /<slug>/settings to /<slug>/settings/profile), permanently (308 keeps the method and body). Coming soon, the app has nothing to show:
// every page goes to www's coming-soon page (307).
//
// The app's home (/) is never a page: it's rewritten to HOME_PATH, which redirects to where someone lands, signed in or
// not, before anything is drawn. A page used with a session sets its cookie again, its lifetime moved on
// (lib/session.ts), and the signed-in hint follows the session's cookie: there while it is, gone once it isn't. The
// hint, on the install's shared domain (COOKIE_DOMAIN), only lets www offer "Open app"; it grants nothing
// (signedInHintName). The browser's analytics, at /ingest, are passed on to PostHog first, with nothing of the
// visitor's but what describes their body (@harbinger/config/analytics).
//
// A page at an address with no workspace of yours answers 404, the app's own not-found page (workspaceGate): asked
// here, since a page streams its 200 before it knows. Every rewrite and redirect to the app's own pages is on the
// origin the request came in on (ownUrl), so Next serves the page in the same request, whatever address the server
// listens at.
export default async function proxy(request: NextRequest) {
  const environment = loadEnvironment(process.env);
  const { pathname, search } = request.nextUrl;
  // Only through the proxy in front, by the origin secret it adds: without it, refused with enforce, logged with
  // report, served with off. The probes are always served (@harbinger/config/origin).
  const refused = originRefusal(request.headers, pathname, originLock(process.env));
  if (refused) {
    return refused;
  }
  const analytics = analyticsSettings(process.env);
  const ingest = analytics && ingestTarget(pathname, search, analytics);
  if (ingest) {
    // Global Privacy Control: whatever the page sends goes nowhere, and the browser is told it's done.
    if (globalPrivacyControl(request.headers)) return new NextResponse(null, { status: 204 });
    return NextResponse.rewrite(ingest, { request: { headers: ingestHeaders(request.headers, ingest) } });
  }
  const nonce = createNonce();
  const csp = contentSecurityPolicy(
    environment,
    nonce,
    process.env.NODE_ENV === "development",
    userContentOrigins(process.env),
    // Plain HTTP only at a loopback address (siteUrl), where an upgrade to HTTPS would break the app's own links.
    siteUrl(process.env, "app").startsWith("http:"),
    // A customer's payment method is added in Stripe's own fields (a customer's Billing page): Stripe.js may load.
    true,
  );
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  // The request's ID, new every time (a caller's is never trusted): the page's log lines carry it, and so does the
  // response, so a report quoting it finds them.
  const requestId = createRequestId();
  forwarded.set(requestIdHeader, requestId);
  const slashless = trailingSlashRedirect(pathname);
  // A workspace's members or invitations under its settings, to the workspace's own page; settings' own address, to
  // their first page.
  const path = slashless ?? pathname;
  const elsewhere = movedFromSettings(path) ?? settingsLanding(path) ?? slashless;
  const closedTo = appComingSoon(process.env);
  const closed = closedTo ? appComingSoonRedirect(pathname, closedTo) : null;
  let res: NextResponse;
  if (closed) {
    res = NextResponse.redirect(closed, 307);
  } else if (elsewhere) {
    res = NextResponse.redirect(ownUrl(elsewhere + search, request), 308);
  } else {
    const session = request.cookies.get(SESSION_COOKIE)?.value;
    const home = landsHome({ method: request.method, pathname });
    const gate = home ? null : await workspaceGate(request, session);
    if (home) {
      res = NextResponse.rewrite(ownUrl(HOME_PATH, request), { request: { headers: forwarded } });
    } else if (gate === "sign-in") {
      res = NextResponse.redirect(ownUrl("/login", request), 307);
    } else if (gate === "not-found") {
      res = NextResponse.rewrite(ownUrl(NOT_FOUND_PATH, request), {
        status: 404,
        request: { headers: forwarded },
      });
    } else {
      res = NextResponse.next({ request: { headers: forwarded } });
    }
    // Someone using a page with their session: the cookie's lifetime moves on with the API's, as it is otherwise. Not
    // on the way home: HOME_PATH may be clearing a refused session, and the page it sends them to moves it on anyway.
    const refreshes =
      Boolean(session) &&
      !home &&
      refreshesSession({ method: request.method, pathname, headers: request.headers, hasSession: true });
    if (session && refreshes) {
      res.cookies.set(SESSION_COOKIE, session, sessionCookie());
    }
    // The hint is for the site alone: an install without one (SITE_PUBLIC_URL=none) has nothing to read it.
    const hint =
      siteUrl(process.env, "www") &&
      signedInHint({
        hasSession: Boolean(session),
        hinted: request.cookies.has(signedInHintName),
        refreshes,
      });
    if (hint === "set") {
      res.cookies.set(
        signedInHintName,
        signedInHintValue,
        signedInHintCookie(siteUrl(process.env, "app"), SESSION_IDLE, cookieDomain(process.env)),
      );
    } else if (hint === "end") {
      res.cookies.delete({
        name: signedInHintName,
        ...signedInHintCookie(siteUrl(process.env, "app"), 0, cookieDomain(process.env)),
      });
    }
  }
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  return res;
}

// Next's own route for the root's not-found page (app/not-found.tsx), which it serves with a 404.
const NOT_FOUND_PATH = "/_not-found";

/**
 * Whether a page at /<slug> is there to be loaded, decided before it streams: a page at a workspace's address draws its
 * frame at once and only then learns there's no workspace, by which time its 200 is sent. So a page load (pageLoad:
 * never a client-side navigation or a prefetch, whose status nobody sees) at an address that isn't a workspace of yours is "not-found": none
 * could be there (workspaceAt), or the API, asked as the page would ask it, says you have none there. Signed out, it's
 * "sign-in", as the page would send them, whatever is there: being signed out says nothing of what exists. Null lets
 * the page answer, as it does for anything the API can't say (a refused session, an outage).
 */
async function workspaceGate(
  request: NextRequest,
  session: string | undefined,
): Promise<"not-found" | "sign-in" | null> {
  if (!pageLoad(request.method, request.headers)) {
    return null;
  }
  const at = workspaceAt(request.nextUrl.pathname);
  if (at === null) {
    return null;
  }
  if (at === "none") {
    return "not-found";
  }
  if (!session) {
    return "sign-in";
  }
  try {
    const res = await fetch(`${apiOrigin()}/workspaces?slug=${encodeURIComponent(at.slug)}`, {
      headers: {
        Accept: "application/json",
        Authorization: `Bearer ${session}`,
        ...forwardedClient(request.headers, clientSource(process.env), internalToken(process.env)),
      },
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    });
    return workspaceThere(res.status, res.ok ? await res.json() : null) === false ? "not-found" : null;
  } catch {
    return null;
  }
}
