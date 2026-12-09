import { NextResponse, type NextRequest } from "next/server";
import {
  appComingSoon,
  appComingSoonRedirect,
  contentSecurityPolicy,
  createNonce,
  createRequestId,
  loadEnvironment,
  nonceHeader,
  requestIdHeader,
  responseHeaders,
  signedInHintCookie,
  signedInHintName,
  signedInHintValue,
  siteUrl,
  userContentOrigins,
} from "@harbinger/config";
import { analyticsSettings, ingestHeaders, ingestTarget, trailingSlashRedirect } from "@harbinger/config/analytics";
import { originLock, originRefusal } from "@harbinger/config/origin";

import {
  HOME_PATH,
  SESSION_COOKIE,
  SESSION_IDLE,
  landsHome,
  refreshesSession,
  sessionCookie,
  signedInHint,
} from "./lib/session";
import { movedFromSettings } from "./lib/workspaces";

// Every response carries the headers for this environment: noindex everywhere but production, and a
// Content-Security-Policy with a nonce of its own, allowing people's pictures and their uploads from where they're kept
// (userContentOrigins). The page is handed the nonce and the policy on the request: Next puts the nonce on its scripts,
// and the root layout on ours. A path ending in a slash redirects to the path without it (Next's own redirect is off,
// for /ingest), and a workspace's members and invitations from their addresses under its settings to the workspace's
// own (movedFromSettings), permanently (308 keeps the method and body). Coming soon, the app has nothing to show:
// every page goes to www's coming-soon page (307).
//
// The app's home (/) is never a page: it's rewritten to HOME_PATH, which redirects to where someone lands, signed in or
// not, before anything is drawn. A page used with a session sets its cookie again, its lifetime moved on
// (lib/session.ts), and the signed-in hint follows the session's cookie: there while it is, gone once it isn't. The
// hint, on the parent domain, only lets www offer "Open app"; it grants nothing (signedInHintName). The browser's
// analytics, at /ingest, are passed on to PostHog first, with nothing of the visitor's but what describes their body
// (@harbinger/config/analytics).
export default function proxy(request: NextRequest) {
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
  );
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  // The request's ID, new every time (a caller's is never trusted): the page's log lines carry it, and so does the
  // response, so a report quoting it finds them.
  const requestId = createRequestId();
  forwarded.set(requestIdHeader, requestId);
  const slashless = trailingSlashRedirect(pathname);
  // A workspace's members or invitations under its settings, to the workspace's own page.
  const elsewhere = movedFromSettings(slashless ?? pathname) ?? slashless;
  const closedTo = appComingSoon(process.env);
  const closed = closedTo ? appComingSoonRedirect(pathname, closedTo) : null;
  let res: NextResponse;
  if (closed) {
    res = NextResponse.redirect(closed, 307);
  } else if (elsewhere) {
    res = NextResponse.redirect(new URL(elsewhere + search, request.nextUrl), 308);
  } else {
    const session = request.cookies.get(SESSION_COOKIE)?.value;
    const home = landsHome({ method: request.method, pathname });
    res = home
      ? NextResponse.rewrite(new URL(HOME_PATH, request.nextUrl), { request: { headers: forwarded } })
      : NextResponse.next({ request: { headers: forwarded } });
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
        signedInHintCookie(siteUrl(process.env, "app"), SESSION_IDLE),
      );
    } else if (hint === "end") {
      res.cookies.delete({ name: signedInHintName, ...signedInHintCookie(siteUrl(process.env, "app"), 0) });
    }
  }
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  return res;
}
