// How the app describes its calls to the API in its own log: what was asked, how it went and how long it took, so a
// slow page can be traced to the call that made it slow. Kept free of Next.js so node --test runs it as it is.

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * A path as its route's template: no query string, and each ID as {id}. /workspaces/0190…/members?limit=10 is
 * /workspaces/{id}/members. A log names a route, never a raw path: a query can carry a slug or an address.
 */
export function routeTemplate(path: string): string {
  const bare = path.split(/[?#]/, 1)[0];
  return bare
    .split("/")
    .map((segment) => (uuid.test(segment) ? "{id}" : segment))
    .join("/");
}

/**
 * Whether the app logs every call it makes to the API: locally and on staging, where a slow page is worth taking apart,
 * and not in production, where a page's many calls would bury the lines that matter. Read from APP_ENV, never a
 * default: anything else, unset included, logs nothing.
 */
export function logsApiCalls(env: Record<string, string | undefined>): boolean {
  return env.APP_ENV === "local" || env.APP_ENV === "staging";
}

/**
 * One call's log fields: the method, the route's template, the status (0 when no answer came), its duration in
 * milliseconds to a tenth, the API's Request-Id to find its side of it, and the request's own ID. Never the token,
 * a cookie, a body or the query string.
 */
export function apiCallFields(call: {
  method: string;
  path: string;
  status: number;
  startedAt: number;
  endedAt: number;
  requestId?: string;
  apiRequestId?: string;
}): Record<string, unknown> {
  return {
    request_id: call.requestId,
    method: call.method,
    route: routeTemplate(call.path),
    status: call.status,
    duration_ms: Math.round((call.endedAt - call.startedAt) * 10) / 10,
    api_request_id: call.apiRequestId,
  };
}
