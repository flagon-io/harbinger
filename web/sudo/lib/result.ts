// How the console reads the API's answers, as the app does (web/app/lib/result.ts). Kept free of Next.js, so node
// --test runs it as it is.

/** The API's error, as the console shows it: the message, and each field's problems. */
export type ApiError = { message: string; errors?: Record<string, string[]> };

/**
 * An answer from the API, or the lack of one. status 0 means none came: the API couldn't be reached or didn't answer
 * in time. requestId is the API's Request-Id, what its logs are searched by. confirm marks the one 401 that isn't
 * being signed out: the session is good, but the action needs the operator's key again (confirmationChallenge). next
 * is the next page's cursor, for a list that has one.
 */
export type Result<T> =
  | { ok: true; status: number; data: T; next?: string }
  | { ok: false; status: number; error: ApiError; requestId?: string; confirm?: true };

/**
 * Whether a 401's WWW-Authenticate asks for the key again (error="insufficient_user_authentication"): an action
 * without a fresh confirmation, signed over it. Any other 401 means the session is over.
 */
export function confirmationChallenge(header: string | null): boolean {
  return /\berror\s*=\s*"?insufficient_user_authentication\b/i.test(header ?? "");
}

/** Whether the API refused the session itself (a 401 that isn't asking for the key again): signed out. */
export function signedOut(res: Result<unknown>): boolean {
  return !res.ok && res.status === 401 && !res.confirm;
}

/** The next page's URL, from a list's Link header (rel="next"), or undefined on the last page. */
export function nextPage(link: string | null): string | undefined {
  for (const part of (link ?? "").split(",")) {
    const match = /^\s*<([^>]*)>\s*;(.*)$/.exec(part);
    if (match && /(?:^|;)\s*rel\s*=\s*"?next"?\s*(?:;|$)/i.test(match[2])) {
      return match[1];
    }
  }
  return undefined;
}

/**
 * The next page's cursor, from a list's Link header: the one thing the console carries in its own address, so a page
 * of a list is asked for again only as the API named it, never as a URL someone handed in.
 */
export function nextCursor(link: string | null): string | undefined {
  const next = nextPage(link);
  if (!next) return undefined;
  try {
    return new URL(next, "http://api.invalid").searchParams.get("cursor") ?? undefined;
  } catch {
    return undefined;
  }
}

/** The status of a call that got no answer at all. */
export const UNREACHABLE = 0;

const unreachable: ApiError = { message: "We couldn't reach Harbinger just now. Try again in a moment." };
const failed: ApiError = { message: "Something went wrong on our side. Try again in a moment." };

/** Settles a call to the API into a Result, never a throw: a refused connection or a timeout is an answer too. */
export async function settle<T>(call: () => Promise<Response>): Promise<Result<T>> {
  let res: Response;
  try {
    res = await call();
  } catch {
    return { ok: false, status: UNREACHABLE, error: unreachable };
  }
  let json: unknown;
  try {
    json = res.status === 204 ? undefined : await res.json();
  } catch {
    json = undefined;
  }
  if (res.ok) {
    const next = nextCursor(res.headers.get("Link"));
    return next === undefined
      ? { ok: true, status: res.status, data: json as T }
      : { ok: true, status: res.status, data: json as T, next };
  }
  const error = isApiError(json) ? json : failed;
  const requestId = res.headers.get("Request-Id") ?? undefined;
  if (res.status === 401 && confirmationChallenge(res.headers.get("WWW-Authenticate"))) {
    return { ok: false, status: res.status, error, requestId, confirm: true };
  }
  return { ok: false, status: res.status, error, requestId };
}

function isApiError(json: unknown): json is ApiError {
  return typeof json === "object" && json !== null && typeof (json as ApiError).message === "string";
}

/** Each field's first problem, by its name, for a form to show beside the field. */
export function fieldErrors(error: ApiError): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [field, messages] of Object.entries(error.errors ?? {})) {
    if (messages.length > 0) out[field.replace(/^body\./, "")] = messages[0];
  }
  return out;
}

/**
 * Thrown when the API can't say what a page needs: it's down, slow, or failed. The page's error boundary shows it as
 * an error to retry, never as "signed out" or "not found". The message, which carries the API's Request-Id, is for
 * the server's log.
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
