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
  singleWorkspaceRedirect,
  workspaceMode,
  wwwRedirect,
} from "@harbinger/config";
import {
  analyticsSettings,
  globalPrivacyControl,
  ingestHeaders,
  ingestTarget,
  trailingSlashRedirect,
} from "@harbinger/config/analytics";
import { llmsLinkHeader } from "@harbinger/config/llms";
import { originLock, originRefusal } from "@harbinger/config/origin";

import { publicPaths } from "./lib/marketing";
import { movedToApp } from "./lib/moved";
import { appUrl, ownUrl } from "./lib/site";

// www. redirects to the bare domain, permanently (308 keeps the method and body). Coming soon, every other page
// redirects to /, for now (307). Where the install runs a single workspace, the site has nothing to market: every page
// redirects to the app's home (307), which opens the workspace. Open, a page that isn't www's own is the app's (signing in and up, a workspace, a
// person's settings, an invitation): it redirects permanently (308) to the same path and query there, so a link or
// bookmark with www's address still lands (lib/moved.ts). Every response, the redirects included, carries the headers for this
// environment: noindex everywhere but production, and a Content-Security-Policy with a nonce of its own. The page is
// handed the nonce and the policy on the request: Next puts the nonce on its scripts, and the root layout on ours. The
// browser's analytics, at /ingest, are passed on to PostHog first, with nothing of the visitor's but what describes
// their body (@harbinger/config/analytics).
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
    // Global Privacy Control: whatever the page sends goes nowhere, and the browser is told it's done.
    if (globalPrivacyControl(request.headers)) return new NextResponse(null, { status: 204 });
    return NextResponse.rewrite(ingest, { request: { headers: ingestHeaders(request.headers, ingest) } });
  }
  const nonce = createNonce();
  const csp = contentSecurityPolicy(environment, nonce, process.env.NODE_ENV === "development");
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  // The request's ID, new every time (a caller's is never trusted): the page's log lines carry it, and so does the
  // response, so a report quoting it finds them.
  const requestId = createRequestId();
  forwarded.set(requestIdHeader, requestId);
  // www. to the bare domain; a path ending in a slash to the path without it (Next's own redirect is off, for /ingest).
  const slashless = trailingSlashRedirect(pathname);
  const target =
    wwwRedirect(request.headers.get("host"), (slashless ?? pathname) + search) ??
    (slashless && new URL(slashless + search, request.nextUrl).toString());
  const closed = comingSoon(process.env) ? comingSoonRedirect(pathname) : null;
  const moved = closed ? null : movedToApp(slashless ?? pathname, search, appUrl());
  // Coming soon wins: the app sends everyone to the coming-soon page, which must stay put. A page that moved to the
  // app goes to its own address there.
  const single =
    !comingSoon(process.env) && !moved && workspaceMode(process.env) === "single"
      ? singleWorkspaceRedirect(pathname, appUrl())
      : null;
  let res: NextResponse;
  if (target) {
    res = NextResponse.redirect(target, 308);
  } else if (closed) {
    res = NextResponse.redirect(new URL(closed, request.nextUrl), 307);
  } else if (moved) {
    res = NextResponse.redirect(moved, 308);
  } else if (single) {
    res = NextResponse.redirect(single, 307);
  } else {
    res = NextResponse.next({ request: { headers: forwarded } });
    if (!comingSoon(process.env) && (publicPaths as readonly string[]).includes(pathname)) {
      // A page points an agent to the llms.txt that covers it.
      res.headers.set("Link", llmsLinkHeader(`${ownUrl()}/llms.txt`));
    }
  }
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  return res;
}
