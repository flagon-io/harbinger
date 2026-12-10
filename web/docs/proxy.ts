import { isMarkdownPreferred } from "fumadocs-core/negotiation";
import { NextRequest, NextResponse } from "next/server";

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
  teamDocsEnabled,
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

import { pageOfCard } from "@/lib/cards";
import { markdownPath } from "@/lib/llms";
import { getDocument } from "@/lib/reference/document";
import { isReferencePage } from "@/lib/reference/pages";
import { isTeamUrl } from "@/lib/sections";
import { urls } from "@/lib/site";

export default async function proxy(request: NextRequest) {
  const environment = loadEnvironment(process.env);
  // The browser's analytics, at /ingest, are passed on to PostHog first, with nothing of the visitor's but what
  // describes their body (@harbinger/config/analytics).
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
  // Every response gets a Content-Security-Policy with a nonce of its own. The page is handed the nonce and the policy
  // on the request: Next puts the nonce on its scripts, and the root layout on ours.
  const nonce = createNonce();
  const csp = contentSecurityPolicy(environment, nonce, process.env.NODE_ENV === "development");
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  // The request's ID, new every time (a caller's is never trusted): the page's log lines carry it, and so does the
  // response, so a report quoting it finds them.
  const requestId = createRequestId();
  forwarded.set(requestIdHeader, requestId);
  // A page's markdown (/get-started.md, served from /llms.mdx/...) and its card (/og/get-started): where the team's
  // sections don't show, theirs are 404 as their pages are.
  const page = (pageOfCard(pathname) ?? pathname).replace(/^\/llms\.mdx/, "").replace(/\.(md|txt)$/, "");
  const closed = comingSoon(process.env) ? comingSoonRedirect(pathname) : null;
  // A path ending in a slash goes to the path without it: Next's own redirect is off, for /ingest.
  const slashless = trailingSlashRedirect(pathname);
  // A page with markdown of its own: served at the page's address to an agent asking for markdown, and named in the
  // page's Link header, with the llms.txt covering it.
  const markdown = markdownPath(pathname);
  let res: NextResponse;
  if (slashless) {
    res = NextResponse.redirect(new URL(slashless + search, request.nextUrl), 308);
  } else if (closed) {
    // Coming soon: every page, its markdown, search and llms.txt included, goes to / and the coming-soon page.
    res = NextResponse.redirect(new URL(closed, request.nextUrl), 307);
  } else if (!teamDocsEnabled(environment) && isTeamUrl(page)) {
    // The site's own 404 page, themed like any other, rather than a bare "Not found".
    res = NextResponse.rewrite(new URL("/_not-found", request.nextUrl), {
      status: 404,
      request: { headers: forwarded },
    });
  } else if (markdown && isMarkdownPreferred(request)) {
    // An agent asking for markdown gets the page's markdown at the page's own address: its .md address, which
    // next.config.mjs's rewrite then serves from /llms.mdx, as it does when asked for by name.
    res = NextResponse.rewrite(new URL(markdown, request.nextUrl), { request: { headers: forwarded } });
  } else if (isReferencePage(pathname) && !(await referenceReadable())) {
    // The reference is rendered from the running API, and it can't be read: the page says so, and the status says
    // it's for now (503), so nothing caches or indexes the apology as the page. A page can't set its own status, so
    // it's set here, on the page rendered at its own address.
    res = NextResponse.rewrite(request.nextUrl, {
      status: 503,
      headers: { "Retry-After": "60" },
      request: { headers: forwarded },
    });
  } else {
    res = NextResponse.next({ request: { headers: forwarded } });
  }
  // Every response carries the headers for this environment: noindex everywhere but production.
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  if (markdown && res.status === 200) {
    // One address answers in HTML or in markdown, by Accept: a cache keeps the two apart.
    const { docs } = urls();
    res.headers.set("Vary", "Accept");
    res.headers.set("Link", llmsLinkHeader(`${docs}/llms.txt`, `${docs}${markdown}`));
  }
  if (res.status === 503) {
    res.headers.set("X-Robots-Tag", "noindex"); // in production too
  }
  return res;
}

// Whether the API's document can be read. Read once per server, as the pages read it (getDocument), and tried again
// on each request until it can.
function referenceReadable(): Promise<boolean> {
  return getDocument().then(
    () => true,
    () => false,
  );
}
