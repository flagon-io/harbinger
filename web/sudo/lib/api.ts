import { cookies, headers as incomingHeaders } from "next/headers";
import { redirect } from "next/navigation";
import { connection } from "next/server";
import { cache } from "react";

import { requestIdHeader } from "@harbinger/config";
import { log } from "@harbinger/config/log";
import { clientSource, internalToken } from "@harbinger/config/origin";

import { apiCallFields, logsApiCalls } from "./api-log";
import { apiOrigin } from "./api-origin";
import { forwardedClient } from "./client-ip";
import { assertionHeader, gateAssertion, loadGate } from "./gate";
import { ApiUnavailableError, settle, signedOut, type Result } from "./result";
import { SESSION_REFUSED_PATH, sessionCookieName } from "./session";
import type { OperatorSession } from "./types";

export type { Result };

// The console calls the API from its server alone, never the browser, as the app does: on Fly the API is on the
// private network (API_ORIGIN), and the operator session's token never leaves its cookie for a script to read. Every
// call carries the token as Authorization: Bearer, the operator's address with the internal token (client-ip.ts), and,
// behind the proxy gate, the proxy's assertion (Harbinger-Gate-Assertion), since the API checks the gate again.

/** The operator session's token, from its cookie, if there is one. */
export async function sessionToken(): Promise<string | undefined> {
  return (await cookies()).get(sessionCookieName(process.env))?.value;
}

/**
 * Calls the API as the operator signed in, if anyone. Never cached: every answer depends on who's asking. Never throws:
 * when the API can't be reached or doesn't answer in time, the result says so (status 0). body is sent as it is when
 * it's text, so an action's body is byte for byte what its confirmation named, and as JSON otherwise; its Content-Type
 * is JSON's unless extra names another (a merge patch's).
 */
export async function api<T>(
  method: string,
  path: string,
  body?: unknown,
  extra: Record<string, string> = {},
): Promise<Result<T>> {
  return apiAs<T>(await sessionToken(), method, path, body, extra);
}

/** Calls the API with this token, whatever the cookie holds: for signing in, before there's a cookie. */
export async function apiAs<T>(
  token: string | undefined,
  method: string,
  path: string,
  body?: unknown,
  extra: Record<string, string> = {},
): Promise<Result<T>> {
  // A call is made for a request, never while a page is prerendered.
  await connection();
  const incoming = await incomingHeaders();
  const headers: Record<string, string> = {
    ...extra,
    Accept: "application/json",
    ...forwardedClient(incoming, clientSource(process.env), internalToken(process.env)),
  };
  const assertion = gateAssertion(loadGate(process.env), incoming);
  if (assertion) {
    headers[assertionHeader] = assertion;
  }
  if (body !== undefined && !headers["Content-Type"]) {
    headers["Content-Type"] = "application/json";
  }
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  const startedAt = performance.now();
  let answer: Response | undefined;
  const res = await settle<T>(async () => {
    answer = await fetch(apiOrigin() + path, {
      method,
      headers,
      body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    return answer;
  });
  if (logsApiCalls(process.env)) {
    log(
      "DEBUG",
      "called the API",
      apiCallFields({
        method,
        path,
        status: res.status,
        startedAt,
        endedAt: performance.now(),
        requestId: incoming.get(requestIdHeader) ?? undefined,
        apiRequestId: answer?.headers.get("Request-Id") ?? undefined,
      }),
    );
  }
  return res;
}

/** Whether the API answers its readiness probe within five seconds: the console's own /readyz asks. */
export async function apiReady(): Promise<boolean> {
  try {
    const res = await fetch(apiOrigin() + "/readyz", { cache: "no-store", signal: AbortSignal.timeout(5000) });
    return res.ok;
  } catch {
    return false;
  }
}

/**
 * The operator signed in, and their session, once a request, however many parts of the page ask: with no session, or
 * one the API no longer takes (401), they're sent to sign in, by way of SESSION_REFUSED_PATH, which clears the cookie.
 * Any other failure throws ApiUnavailableError, for the error boundary: an API that's down isn't being signed out.
 */
export const currentSession = cache(async (): Promise<OperatorSession> => {
  if (!(await sessionToken())) {
    redirect(SESSION_REFUSED_PATH);
  }
  const res = await api<OperatorSession>("GET", "/operator-sessions/current");
  return orSignIn(res, "/operator-sessions/current");
});

/**
 * A page's answer from the API: its data, or, for a session the API refused, sign-in (by SESSION_REFUSED_PATH). Any
 * other failure but a 404 throws ApiUnavailableError; a 404 is null, for the page to say there's nothing there.
 */
export function orSignIn<T>(res: Result<T>, route: string): T;
export function orSignIn<T>(res: Result<T>, route: string, missing: "allow-404"): T | null;
export function orSignIn<T>(res: Result<T>, route: string, missing?: "allow-404"): T | null {
  if (res.ok) {
    return res.data;
  }
  if (signedOut(res)) {
    redirect(SESSION_REFUSED_PATH);
  }
  if (missing && (res.status === 404 || res.status === 422)) {
    return null;
  }
  throw new ApiUnavailableError(route, res.status, res.requestId);
}
