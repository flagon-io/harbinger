import { NextResponse, type NextRequest } from "next/server";
import {
  appComingSoonRedirect,
  comingSoon,
  contentSecurityPolicy,
  createNonce,
  createRequestId,
  loadEnvironment,
  nonceHeader,
  requestIdHeader,
  responseHeaders,
  userContentOrigins,
} from "@harbinger/config";
import { analyticsSettings, ingestHeaders, ingestTarget, trailingSlashRedirect } from "@harbinger/config/analytics";

// Every response carries the headers for this environment: noindex everywhere but production, and a
// Content-Security-Policy with a nonce of its own, allowing people's pictures and their uploads from where they're kept
// (userContentOrigins). The page is handed the nonce and the policy on the request: Next puts the nonce on its scripts,
// and the root layout on ours. A path ending in a slash redirects to the path without it (Next's own redirect is off,
// for /ingest). Coming soon, the app has nothing to show: every page goes to www's coming-soon page (307). The
// browser's analytics, at /ingest, are passed on to PostHog first, with nothing of the visitor's but what describes
// their body (@harbinger/config/analytics).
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
  const slashless = trailingSlashRedirect(pathname);
  const closed = comingSoon(process.env) ? appComingSoonRedirect(pathname, environment) : null;
  let res: NextResponse;
  if (closed) {
    res = NextResponse.redirect(closed, 307);
  } else if (slashless) {
    res = NextResponse.redirect(new URL(slashless + search, request.nextUrl), 308);
  } else {
    res = NextResponse.next({ request: { headers: forwarded } });
  }
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  return res;
}
