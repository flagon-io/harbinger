import { createRemoteJWKSet, type JWTVerifyGetKey } from "jose";
import { NextResponse, type NextRequest } from "next/server";

import {
  contentSecurityPolicy,
  createNonce,
  createRequestId,
  livenessPath,
  loadEnvironment,
  nonceHeader,
  readinessPath,
  requestIdHeader,
  responseHeaders,
} from "@harbinger/config";
import { clientAddress, clientSource, originLock, originRefusal } from "@harbinger/config/origin";

import { admit, gatePage, gateRefusal, loadGate } from "./lib/gate";
import { needsSignIn, SIGN_IN_PATH, sessionCookieName, sudoUrl } from "./lib/session";

// Every request to the console passes here before anything of it runs. First the origin lock, as every app's
// (@harbinger/config/origin); then the gate (lib/gate.ts, docs/engineering/operators.md#the-gate): a request outside
// it is answered with a plain page saying so, 403, with no script, style or anything else of the console's, and one the
// gate can't tell while the proxy's keys can't be fetched, 503. Only the probes go around it, so the platform's health
// checks reach the process. Inside it, every response carries the environment's headers and a Content-Security-Policy
// with a nonce of its own, as the app's do, and a page load without a session goes to the sign-in first.
export default async function proxy(request: NextRequest) {
  const environment = loadEnvironment(process.env);
  const { pathname } = request.nextUrl;
  const refused = originRefusal(request.headers, pathname, originLock(process.env));
  if (refused) {
    return refused;
  }
  const requestId = createRequestId();
  const probe = pathname === livenessPath || pathname === readinessPath;
  if (!probe) {
    const admission = await admit(
      loadGate(process.env),
      { headers: request.headers, clientAddress: clientAddress(request.headers, clientSource(process.env)) },
      proxyKeys,
    );
    if (admission !== "admitted") {
      const res = new NextResponse(gatePage(admission), {
        status: gateRefusal(admission).status,
        headers: {
          "Content-Type": "text/html; charset=utf-8",
          "Cache-Control": "no-store",
          "Content-Security-Policy": "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
        },
      });
      for (const [name, value] of Object.entries(responseHeaders(environment))) res.headers.set(name, value);
      res.headers.set(requestIdHeader, requestId);
      return res;
    }
  }
  const nonce = createNonce();
  const csp = contentSecurityPolicy(
    environment,
    nonce,
    process.env.NODE_ENV === "development",
    null,
    sudoUrl(process.env).startsWith("http:"),
  );
  const forwarded = new Headers(request.headers);
  forwarded.set(nonceHeader, nonce);
  forwarded.set("Content-Security-Policy", csp);
  forwarded.set(requestIdHeader, requestId);
  const hasSession = request.cookies.has(sessionCookieName(process.env));
  const res = needsSignIn({ method: request.method, pathname, hasSession })
    ? NextResponse.redirect(new URL(SIGN_IN_PATH, request.nextUrl), 307)
    : NextResponse.next({ request: { headers: forwarded } });
  for (const [name, value] of Object.entries(responseHeaders(environment))) {
    res.headers.set(name, value);
  }
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set(requestIdHeader, requestId);
  // Nothing of the console's is kept by the browser or anything between, but Next's own built files: every page is
  // one operator's.
  if (!pathname.startsWith("/_next/static/")) {
    res.headers.set("Cache-Control", "no-store");
  }
  return res;
}

// The proxy gate's keys (SUDO_GATE_KEYS_URL), fetched once and kept ten minutes, as the API keeps them: past that, or
// for a key it hasn't seen, fetched again, and while that fails, nothing is let in. One set a process.
let keys: { url: string; set: JWTVerifyGetKey } | undefined;

function proxyKeys(): JWTVerifyGetKey {
  const gate = loadGate(process.env);
  if (gate.mode !== "proxy") {
    throw new Error("the proxy gate's keys, without the proxy gate");
  }
  if (keys?.url !== gate.keysUrl) {
    keys = {
      url: gate.keysUrl,
      set: createRemoteJWKSet(new URL(gate.keysUrl), { cacheMaxAge: 10 * 60_000, timeoutDuration: 5000 }),
    };
  }
  return keys.set;
}
