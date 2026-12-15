// How the app reads the API's answers, kept free of Next.js so node --test runs it as it is.

import type { ApiError } from "./session";

/**
 * An answer from the API, or the lack of one. status 0 means none came: the API couldn't be reached or didn't answer
 * in time. requestId is the API's Request-Id, what support searches its logs by. stepUp marks the one 401 that isn't
 * being signed out: the session is good, but what was asked needs a recent sign-in (stepUpChallenge).
 */
export type Result<T> =
  | { ok: true; status: number; data: T; next?: string; total?: string }
  | { ok: false; status: number; error: ApiError; requestId?: string; stepUp?: true };

/**
 * The API's answer for something that doesn't exist, without asking: what a page answers for an ID in its URL that
 * isn't of the type it shows (isTypeId), which the API would refuse with 422 rather than look for.
 */
export function noSuch<T>(): Result<T> {
  return { ok: false, status: 404, error: { message: "There's no such thing." } };
}

/**
 * Whether a 401's WWW-Authenticate asks for a recent sign-in (RFC 9470's step-up challenge,
 * error="insufficient_user_authentication") rather than refusing the session: "confirm it's you", and the session
 * stays signed in. Any other 401 means the session is over.
 */
export function stepUpChallenge(header: string | null): boolean {
  return /\berror\s*=\s*"?insufficient_user_authentication\b/i.test(header ?? "");
}

/** Whether the API refused the session itself (a 401 that isn't asking for a recent sign-in): signed out. */
export function signedOut(res: Result<unknown>): boolean {
  return !res.ok && res.status === 401 && !res.stepUp;
}

/**
 * The next page of a list, from its answer's Link header (rel="next"), or undefined on the last page. The API
 * paginates by cursor and names the next page only there; the URL is followed as it is, never taken apart.
 */
export function nextPage(link: string | null): string | undefined {
  for (const part of (link ?? "").split(",")) {
    const match = /^\s*<([^>]*)>\s*;(.*)$/.exec(part);
    if (match && /(?:^|;)\s*rel\s*=\s*"?next"?\s*(?:;|$)/i.test(match[2])) {
      return match[1];
    }
  }
  return undefined;
}

/** The status of a call that got no answer at all. */
export const UNREACHABLE = 0;

const unreachable: ApiError = { message: "We couldn't reach Harbinger just now. Try again in a moment." };
const failed: ApiError = { message: "Something went wrong on our side. Try again in a moment." };

/**
 * Settles a call to the API into a Result, never a throw: a refused connection or a timeout is an answer the page
 * has to handle (an error state, a form's message), not a crash that looks like something else.
 */
export async function settle<T>(call: () => Promise<Response>): Promise<Result<T>> {
  let res: Response;
  try {
    res = await call();
  } catch {
    return { ok: false, status: UNREACHABLE, error: unreachable };
  }
  let json: unknown;
  try {
    json = await res.json();
  } catch {
    json = undefined;
  }
  if (res.ok) {
    const next = nextPage(res.headers.get("Link"));
    // A list asked to count (count=true) says how many in Total-Count: a number, or 10000+ past its cap.
    const total = res.headers.get("Total-Count") ?? undefined;
    return {
      ok: true,
      status: res.status,
      data: json as T,
      ...(next === undefined ? {} : { next }),
      ...(total === undefined ? {} : { total }),
    };
  }
  const error = isApiError(json) ? json : failed;
  const requestId = res.headers.get("Request-Id") ?? undefined;
  if (res.status === 401 && stepUpChallenge(res.headers.get("WWW-Authenticate"))) {
    return { ok: false, status: res.status, error, requestId, stepUp: true };
  }
  return { ok: false, status: res.status, error, requestId };
}

function isApiError(json: unknown): json is ApiError {
  return typeof json === "object" && json !== null && typeof (json as ApiError).message === "string";
}

const notFound: ApiError = { message: "There's nothing here." };

/**
 * The one item of a list's answer that matches, as a Result of its own: the list's failure as it is, and no match as
 * 404, as if it had been asked for by itself. How the app finds a workspace by its slug, in a list of the caller's own:
 * someone else's and none at all are the same empty list, so the same 404.
 */
export function only<T>(res: Result<T[]>, matches: (item: T) => boolean): Result<T> {
  if (!res.ok) {
    return res;
  }
  const item = res.data.find(matches);
  return item === undefined
    ? { ok: false, status: 404, error: notFound }
    : { ok: true, status: res.status, data: item };
}

/**
 * Thrown when the API can't say what a page needs: it's down, slow, or failed. The page's error boundary shows it as
 * an error to retry, never as "signed out" or "no such workspace". The message, which carries the API's Request-Id,
 * is for the server's log; the person sees the boundary's own words.
 */
export class ApiUnavailableError extends Error {
  readonly status: number;
  readonly requestId?: string;

  constructor(path: string, status: number, requestId?: string) {
    super(
      status === UNREACHABLE
        ? `the API didn't answer ${path}`
        : `the API answered ${path} with ${status}${requestId ? ` (request ${requestId})` : ""}`,
    );
    this.name = "ApiUnavailableError";
    this.status = status;
    this.requestId = requestId;
  }
}

/** Who's signed in, from the API's answer to /users/me: null only when it says no one (401); else it throws. */
export function signedInUser<T>(res: Result<T>): T | null {
  if (res.ok) {
    return res.data;
  }
  if (signedOut(res)) {
    return null;
  }
  throw new ApiUnavailableError("/users/me", res.status, res.requestId);
}

/**
 * Whether a sign-in page should send someone home: only when the API says they're signed in. When it can't say (an
 * outage), the page shows its form all the same, and submitting it says what's wrong; a page for signing in must
 * never become an error page because the API is down. Any other throw is passed on.
 */
export async function knownSignedIn(lookup: () => Promise<unknown>): Promise<boolean> {
  try {
    return (await lookup()) !== null;
  } catch (err) {
    if (err instanceof ApiUnavailableError) {
      return false;
    }
    throw err;
  }
}
