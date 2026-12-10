// The workspace you were last in, so your settings, which are no workspace's, can take you back to it, and choosing a
// workspace (WORKSPACE_PICKER) offers it first. Kept in a cookie the workspace's pages write as they're shown: read on
// the server, so the way back is drawn with the page, and again in the browser whenever your settings are shown, since
// the router may show a copy of them it kept from before. It holds a slug alone, and is trusted for nothing: only a
// workspace you're still in is offered. Kept free of Next.js and React, and of everything else, so node --test runs it
// as it is and every workspace's page, which writes the cookie, ships nothing more for it.

/**
 * Choosing a workspace: the page someone in several lands on, to say which they came for, and where the way back to
 * your workspaces goes. A reserved slug, so no workspace can shadow it.
 */
export const WORKSPACE_PICKER = "/workspaces";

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

/** Where your settings' way back goes, and what it says; `make` when it's making your first workspace. */
export type WayBack = { href: string; label: string; make?: true };

/**
 * The way back from your settings: to the workspace the cookie names, while you're still in it; making one when
 * you're in none, never home, which would only send you there; otherwise to choosing one of your workspaces
 * (WORKSPACE_PICKER), which opens the one you're in when there's only one. Where the install runs a single workspace
 * (single), to it, whatever the cookie says: there's no other to have been in; and home while it can't be listed. Your
 * workspaces are null when they couldn't be listed: not knowing is never taken for having none.
 */
export function wayBack(
  workspaces: readonly { slug: string; name: string }[] | null,
  cookie: string | undefined,
  single = false,
): WayBack {
  if (workspaces?.length === 0) {
    return { href: "/new", label: "Make a workspace", make: true };
  }
  const slug = cookie && safeDecode(cookie);
  const last = single ? workspaces?.[0] : slug ? workspaces?.find((w) => w.slug === slug) : undefined;
  if (last) {
    return { href: `/${last.slug}`, label: `Back to ${last.name}` };
  }
  return { href: single ? "/" : WORKSPACE_PICKER, label: "Back to workspaces" };
}

/**
 * Your workspaces as the picker shows them: the one the cookie names first, while you're still in it, with its slug
 * (last) to mark it by; the rest in the order they came.
 */
export function lastFirst<T extends { slug: string }>(
  workspaces: readonly T[],
  cookie: string | undefined,
): { workspaces: T[]; last?: string } {
  const slug = cookie && safeDecode(cookie);
  const last = slug ? workspaces.find((w) => w.slug === slug) : undefined;
  return last
    ? { workspaces: [last, ...workspaces.filter((w) => w !== last)], last: last.slug }
    : { workspaces: [...workspaces] };
}

function safeDecode(value: string): string | undefined {
  try {
    return decodeURIComponent(value);
  } catch {
    return undefined;
  }
}
