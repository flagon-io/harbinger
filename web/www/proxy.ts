import { NextResponse, type NextRequest } from "next/server";
import {
  comingSoon,
  comingSoonRedirect,
  contentSecurityPolicy,
  createNonce,
  createRequestId,
  loadEnvironment,
  nonceHeader,
  requestIdHeader,
  responseHeaders,
  userContentOrigins,
  wwwRedirect,
} from "@harbinger/config";
import { analyticsSettings, ingestHeaders, ingestTarget, trailingSlashRedirect } from "@harbinger/config/analytics";

import { HOME_PATH, SESSION_COOKIE, landsSignedIn, refreshesSession, sessionCookie } from "./lib/session";
import { movedFromSettings } from "./lib/workspaces";

// www. redirects to the bare domain, permanently (308 keeps the method and body), and so do a workspace's members and
// invitations from their old addresses under its settings (movedFromSettings). Coming soon, every other page
// redirects to /, for now (307). Every response, the redirects included, carries the headers for this environment:
// noindex everywhere but production, and a Content-Security-Policy with a nonce of its own, allowing people's pictures
// and their uploads from where they're kept (userContentOrigins). The page is handed the
// nonce and the policy on the request: Next puts the nonce on its scripts, and the root layout on ours. A page used
// with a session sets its cookie again, its lifetime moved on (lib/session.ts). Home with a session is rewritten to
// HOME_PATH, which redirects to where they land before anything is drawn. The browser's analytics, at /ingest, are
// passed on to PostHog first, with nothing of the visitor's but what describes their body
// (@harbinger/config/analytics).
export default function proxy(request: NextRequest) {
  const environment = loadEnvironment(process.env);
  const { pathname, search } = request.nextUrl;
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
  );
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  // The request's ID, new every time (a caller's is never trusted): the page's log lines carry it, and so does the
  // response, so a report quoting it finds them.
  const requestId = createRequestId();
  forwarded.set(requestIdHeader, requestId);
  // www. to the bare domain; a path ending in a slash to the path without it (Next's own redirect is off, for /ingest).
  const slashless = trailingSlashRedirect(pathname);
  // A page that moved out of a workspace's settings, to where it is now.
  const elsewhere = movedFromSettings(slashless ?? pathname) ?? slashless;
  const target =
    wwwRedirect(request.headers.get("host"), (elsewhere ?? pathname) + search) ??
    (elsewhere && new URL(elsewhere + search, request.nextUrl).toString());
  const isComingSoon = comingSoon(process.env);
  const closed = isComingSoon ? comingSoonRedirect(pathname) : null;
  let res: NextResponse;
  if (target) {
    res = NextResponse.redirect(target, 308);
  } else if (closed) {
    res = NextResponse.redirect(new URL(closed, request.nextUrl), 307);
  } else {
    const session = request.cookies.get(SESSION_COOKIE)?.value;
    // Coming soon, home is the notice for everyone, signed in or not.
    const lands = !isComingSoon && landsSignedIn({ method: request.method, pathname, hasSession: Boolean(session) });
    res = lands
      ? NextResponse.rewrite(new URL(HOME_PATH, request.nextUrl), { request: { headers: forwarded } })
      : NextResponse.next({ request: { headers: forwarded } });
    // Someone using a page with their session: the cookie's lifetime moves on with the API's, as it is otherwise. Not
    // on the way home: HOME_PATH may be clearing a refused session, and the page it sends them to moves it on anyway.
    if (
      session &&
      !lands &&
      refreshesSession({ method: request.method, pathname, headers: request.headers, hasSession: true })
    ) {
      res.cookies.set(SESSION_COOKIE, session, sessionCookie());
    }
  }
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  return res;
}
