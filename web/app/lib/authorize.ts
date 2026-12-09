// The authorization endpoint's parameters (docs/engineering/apps.md#the-flow), kept free of Next.js so node --test runs
// it as it is: reading an authorization request from the page's address, rebuilding the address to come back to after
// signing in, and checking where the API says to send the browser.

/** The page's address: the authorization endpoint the API's metadata names. */
export const AUTHORIZE_PATH = "/oauth/authorize";

type SearchParams = Record<string, string | string[] | undefined>;

/** An authorization request's parameters, as POST /authorization-requests takes them. */
export type AuthorizeParams = {
  response_type?: string;
  client_id: string;
  redirect_uri: string;
  scope?: string;
  state?: string;
  code_challenge?: string;
  code_challenge_method?: string;
  resource?: string[];
};

// Each parameter but resource is sent once at most (RFC 6749 §3.1), and is no longer than the API takes.
const single = {
  response_type: 64,
  client_id: 2048,
  redirect_uri: 2048,
  scope: 1024,
  state: 1024,
  code_challenge: 128,
  code_challenge_method: 16,
} as const;

/** The most resource parameters the API takes (RFC 8707 allows several; it refuses more than one, to the client). */
const MAX_RESOURCES = 4;

/**
 * The request's parameters from the page's address, or what's wrong with them, said for the person on the page. Only
 * what makes the request unreadable is caught here: a missing client or redirect URI, a parameter sent twice, one
 * longer than any real one. The rest is the API's to judge, and its answer goes back to the client once the client
 * and its redirect URI check out.
 */
export function authorizeParams(
  search: SearchParams,
): { ok: true; params: AuthorizeParams } | { ok: false; problem: string } {
  const out: Record<string, string> = {};
  for (const [name, max] of Object.entries(single)) {
    const value = search[name];
    if (Array.isArray(value)) {
      return { ok: false, problem: `The app sent ${name} more than once.` };
    }
    if (value === undefined) {
      continue;
    }
    if (value.length > max) {
      return { ok: false, problem: `The app's ${name} is longer than it can be.` };
    }
    out[name] = value;
  }
  if (!out.client_id) {
    return { ok: false, problem: "The app didn't say who it is: the link has no client_id." };
  }
  if (!out.redirect_uri) {
    return { ok: false, problem: "The app didn't say where to send you back: the link has no redirect_uri." };
  }
  const resources = [search.resource ?? []].flat();
  if (resources.length > MAX_RESOURCES) {
    return { ok: false, problem: "The app asked for more resources than it can." };
  }
  const params: AuthorizeParams = { ...out, client_id: out.client_id, redirect_uri: out.redirect_uri };
  if (resources.length > 0) {
    params.resource = resources;
  }
  return { ok: true, params };
}

/** The page's own address, with its parameters as they came: where signing in comes back to. */
export function authorizePath(search: SearchParams): string {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(search)) {
    for (const v of [value ?? []].flat()) {
      query.append(name, v);
    }
  }
  const qs = query.toString();
  return qs ? `${AUTHORIZE_PATH}?${qs}` : AUTHORIZE_PATH;
}

/**
 * Whether a URL the API returned is one the browser may be sent to: http or https only, so no answer, however it
 * came about, can run script on the page (javascript:) as it navigates. Custom schemes, for registered native apps,
 * wait for those apps (phase 2).
 */
export function navigable(url: string): boolean {
  try {
    const { protocol } = new URL(url);
    return protocol === "https:" || protocol === "http:";
  } catch {
    return false;
  }
}
