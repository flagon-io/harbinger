// The workspace you were last in, so your settings, which are no workspace's, can take you back to it. Kept in a
// cookie the workspace's pages write as they're shown: read on the server, so the way back is drawn with the page, and
// again in the browser whenever your settings are shown, since the router may show a copy of them it kept from
// before. It holds a slug alone, and is trusted for nothing: only a workspace you're still in is
// offered. Kept free of Next.js and React so node --test runs it as it is.

/** The cookie: the slug of the workspace last shown, readable by the page (it's written there). */
export const LAST_WORKSPACE_COOKIE = "last_workspace";

/** A year: long enough to outlast any session, so the way back survives signing in again. */
const MAX_AGE = 60 * 60 * 24 * 365;

/** The cookie as document.cookie takes it, for the workspace at slug: the whole app's, never sent to another site. */
export function lastWorkspaceCookie(slug: string, secure: boolean): string {
  return `${LAST_WORKSPACE_COOKIE}=${encodeURIComponent(slug)}; Path=/; Max-Age=${MAX_AGE}; SameSite=Lax${secure ? "; Secure" : ""}`;
}

/** The cookie's value, as written, from a list of cookies as document.cookie gives it. */
export function lastWorkspaceFrom(cookies: string): string | undefined {
  for (const pair of cookies.split(";")) {
    const [name, ...value] = pair.trim().split("=");
    if (name === LAST_WORKSPACE_COOKIE) {
      return value.join("=");
    }
  }
  return undefined;
}

/** Where your settings' way back goes, and what it says. */
export type WayBack = { href: string; label: string };

/**
 * The way back from your settings: to the workspace the cookie names, while you're still in it; otherwise home, which
 * opens your workspace (or making one).
 */
export function wayBack(workspaces: readonly { slug: string; name: string }[], cookie: string | undefined): WayBack {
  const slug = cookie && safeDecode(cookie);
  const last = slug ? workspaces.find((w) => w.slug === slug) : undefined;
  return last ? { href: `/${last.slug}`, label: `Back to ${last.name}` } : { href: "/", label: "Back to workspaces" };
}

function safeDecode(value: string): string | undefined {
  try {
    return decodeURIComponent(value);
  } catch {
    return undefined;
  }
}
