// What the console knows of its own address and its operator's session without asking the API: where it's served,
// the cookie the session's token is kept in, and that cookie's attributes. Kept free of Next.js, so node --test runs it
// as it is.

import { loadEnvironment, originSetting } from "@harbinger/config";

/** The console's address with APP_ENV=local, where it's unset: `make dev`'s port, as the API's default has it. */
export const localSudoUrl = "http://localhost:3003";

/**
 * The console's own address, from SUDO_PUBLIC_URL, as the API reads it: an origin, required outside local (where it
 * defaults to localSudoUrl), HTTPS outside local and test but for a loopback host. Unlike the API, the console can't
 * be "none": it's the console. Throws naming the setting and what it takes, never its value.
 */
export function sudoUrl(env: Record<string, string | undefined>): string {
  const environment = loadEnvironment(env);
  const takes = "an origin, such as https://sudo.example.com";
  const raw = env.SUDO_PUBLIC_URL?.trim() || (environment === "local" ? localSudoUrl : "");
  if (!raw) {
    throw new Error(`SUDO_PUBLIC_URL is not set in ${environment}: it takes ${takes}`);
  }
  if (raw === "none") {
    throw new Error(`SUDO_PUBLIC_URL can't be none in the console itself: it takes ${takes}`);
  }
  let host = "";
  try {
    host = new URL(raw).hostname;
  } catch {
    throw new Error(`SUDO_PUBLIC_URL is not a URL: it takes ${takes}`);
  }
  const loopback = host === "localhost" || host === "127.0.0.1" || host === "[::1]";
  return originSetting("SUDO_PUBLIC_URL", raw, environment !== "local" && environment !== "test" && !loopback);
}

/**
 * The cookie the operator session's token is kept in: __Host-harbinger-sudo, which the browser keeps only if it's
 * Secure, for every path, and on this host alone, so the product, the site and the docs never see it, and none of
 * them can set it. Only with APP_ENV=local, served over plain HTTP, is it harbinger-sudo, without the prefix, since a
 * browser may refuse a Secure cookie from an http address; never anywhere else.
 */
export function sessionCookieName(env: Record<string, string | undefined>): string {
  const local = loadEnvironment(env) === "local" && sudoUrl(env).startsWith("http:");
  return local ? "harbinger-sudo" : "__Host-harbinger-sudo";
}

/**
 * The cookie's attributes: never readable by the page's scripts, never sent from another site (SameSite=Strict), on
 * this host alone (no Domain), for every path, and over HTTPS (Secure) whenever it carries the prefix. It ends when the
 * session does, whatever happens (expiresAt, the API's), and the API ends it sooner after 15 minutes unused.
 */
export function sessionCookie(name: string, expiresAt: string | Date) {
  return {
    httpOnly: true,
    secure: name.startsWith("__Host-"),
    sameSite: "strict" as const,
    path: "/",
    expires: new Date(expiresAt),
  };
}

/** The same cookie's attributes for ending it: the browser drops it at once. */
export function endedSessionCookie(name: string) {
  return { ...sessionCookie(name, new Date(0)), maxAge: 0 };
}

/** Where the console sends someone whose session the API refused (401): a route that clears the cookie first. */
export const SESSION_REFUSED_PATH = "/sign-in/expired";

/** The console's sign-in. */
export const SIGN_IN_PATH = "/sign-in";

/**
 * Whether the proxy sends a request to the sign-in before anything else: a page load (GET or HEAD) without a session's
 * cookie, anywhere but the sign-in itself, the probes and what a page is built from (Next's files, the icons).
 */
export function needsSignIn(request: { method: string; pathname: string; hasSession: boolean }): boolean {
  if (request.hasSession || (request.method !== "GET" && request.method !== "HEAD")) return false;
  const { pathname } = request;
  return !(
    pathname === SIGN_IN_PATH ||
    pathname.startsWith(`${SIGN_IN_PATH}/`) ||
    pathname.startsWith("/_next/") ||
    /^\/(?:livez|readyz|robots\.txt|favicon\.ico|icon\.svg|apple-icon\.png)$/.test(pathname)
  );
}

/** The link to the app's own security settings, where a person adds the passkey the console signs in with. */
export function addPasskeyUrl(app: string): string {
  return `${app}/settings/security`;
}
