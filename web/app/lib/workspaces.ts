// How the app finds the workspace a page is about. Kept free of Next.js so node --test runs it as it is.

import type { Result } from "./result";

const notFound = { message: "There's nothing here." };

/**
 * The workspace at /<slug>, from the signed-in person's own list (GET /workspaces), which a workspace's pages ask
 * for anyway, for its sidebar: no second call to find one that's in it. The list's failure is the answer as it is
 * (401, an outage). A slug that isn't in it is null, to ask the API for it by its slug (workspaceBySlug): it may be
 * on a later page, or a slug the workspace had before (the API finds those for its members for 90 days).
 */
export function workspaceFromList<W extends { slug: string }>(list: Result<W[]>, slug: string): Result<W> | null {
  if (!list.ok) {
    return list;
  }
  const workspace = list.data.find((w) => w.slug === slug);
  return workspace === undefined ? null : { ok: true, status: list.status, data: workspace };
}

/**
 * The workspace the API found for a slug (GET /workspaces?slug=): the one whose slug it is, else the one that had it
 * (its slug has changed since: the page redirects to the new one), else 404, as for someone else's workspace and for
 * none at all. A slug a workspace gave up is held from every other while it redirects, but once the hold ends another
 * may take it: then it's that one, now its own.
 */
export function workspaceFound<W extends { slug: string }>(found: Result<W[]>, slug: string): Result<W> {
  if (!found.ok) {
    return found;
  }
  const workspace = found.data.find((w) => w.slug === slug) ?? found.data[0];
  return workspace === undefined
    ? { ok: false, status: 404, error: notFound }
    : { ok: true, status: found.status, data: workspace };
}

/**
 * The app's own addresses at the top level that a slug could spell: its pages and files beside /<slug>, which win over
 * it. Every one is a slug no workspace may take (services/tenants' reserved), and a test holds this list to the app's
 * routes and public folders.
 */
export const appTopLevel: ReadonlySet<string> = new Set([
  "apple-icon",
  "apps",
  "brand",
  "connections",
  "home",
  "icon",
  "icons",
  "ingest",
  "invitations",
  "livez",
  "login",
  "map",
  "new",
  "oauth",
  "opengraph-image",
  "quote",
  "readyz",
  "settings",
  "signup",
  "sso",
  "workspaces",
]);

/** A workspace's slug, as the API takes one: 3 to 40 lowercase letters, digits and hyphens, a letter or digit at each end. */
const slugShape = /^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$/;

/**
 * What's at an address, for the proxy to answer a page that isn't there with a real 404 before the page streams (a
 * streamed page has sent its 200 by the time it knows): null for an address that isn't a workspace's (the app's own
 * pages and files, Next's, and anything with a dot, a file's), "none" for one no workspace could have (its first
 * segment isn't a slug), and otherwise the slug, for the proxy to ask the API whether it's one of yours.
 */
export function workspaceAt(pathname: string): { slug: string } | "none" | null {
  const first = pathname.split("/")[1] ?? "";
  if (first === "" || first.startsWith("_") || first.includes(".") || appTopLevel.has(first)) {
    return null;
  }
  return slugShape.test(first) ? { slug: first } : "none";
}

/**
 * Whether a request is a page load, the one kind the proxy asks the API about (workspaceAt) before answering: a GET or
 * HEAD for a document, the only response whose status anyone sees. Next.js's router fetches a page's payload for a
 * client-side navigation, and for a prefetch of every link in view, by fetch(), which the browser marks
 * Sec-Fetch-Dest: empty: asked about each, a page with a sidebar of links cost a call to the API a link, every time
 * it loaded. Next.js's own headers (RSC, Next-Router-Prefetch) can't tell them apart: it takes them off the request
 * before the proxy sees it. A client that sends no Sec-Fetch-Dest (curl, a checker) is loading the page.
 */
export function pageLoad(method: string, headers: Pick<Headers, "get">): boolean {
  if (method !== "GET" && method !== "HEAD") {
    return false;
  }
  const dest = headers.get("sec-fetch-dest");
  return dest === null || dest === "document";
}

/**
 * Whether the API's answer to GET /workspaces?slug= says there's a workspace of yours at the slug: true or false when
 * it answered, null when it couldn't say (refused the session, or failed), for the page to deal with as it does.
 */
export function workspaceThere(status: number, body: unknown): boolean | null {
  if (status !== 200 || !Array.isArray(body)) {
    return null;
  }
  return body.length > 0;
}

/**
 * The same page at a workspace's new slug: the address's first segment swapped, the rest and the query kept. Null
 * when the address isn't under the old slug, so nothing redirects anywhere it shouldn't.
 */
export function movedPath(path: string, from: string, to: string): string | null {
  const base = `/${from}`;
  if (path !== base && !path.startsWith(`${base}/`) && !path.startsWith(`${base}?`)) {
    return null;
  }
  return `/${to}${path.slice(base.length)}`;
}

/**
 * Where a workspace's members or invitations under its settings (/<slug>/settings/members,
 * /<slug>/settings/invitations) go, or null: to the workspace's own pages (/<slug>/members,
 * /<slug>/members/invitations), so those addresses, bookmarked or in an email, arrive. Anything under them goes with
 * them; anything else stays where it is.
 */
export function movedFromSettings(pathname: string): string | null {
  const match = /^\/([^/]+)\/settings\/(members|invitations)(\/.*)?$/.exec(pathname);
  if (!match) {
    return null;
  }
  const [, slug, page, rest = ""] = match;
  return `/${slug}/${page === "members" ? "members" : "members/invitations"}${rest}`;
}

/** A role in a workspace. */
export type Role = "owner" | "admin" | "member";

const ROLE_LABEL: Record<Role, string> = { owner: "Owner", admin: "Admin", member: "Member" };

/** A role as people read it ("Owner"); one www doesn't know yet as the API wrote it, rather than nothing. */
export function roleLabel(role: string): string {
  return Object.hasOwn(ROLE_LABEL, role) ? ROLE_LABEL[role as Role] : role;
}

/**
 * Something a member may do in a workspace, as the API decides it (services/tenants/permissions.go). The app only hides
 * or disables what the API would refuse; the API is the one that refuses.
 */
export type Permission =
  | "manageMembers"
  | "manageOwners"
  | "rename"
  | "administer"
  | "seeDomains"
  | "manageDomains"
  | "manageTeams"
  | "manageObjects"
  | "manageAccessTokens"
  | "manageConnections"
  | "managePayments"
  | "shareViews";

const PERMISSIONS: Record<Role, readonly Permission[]> = {
  owner: [
    "manageMembers",
    "manageOwners",
    "rename",
    "administer",
    "seeDomains",
    "manageDomains",
    "manageTeams",
    "manageObjects",
    "manageAccessTokens",
    "manageConnections",
    "managePayments",
    "shareViews",
  ],
  admin: [
    "manageMembers",
    "rename",
    "seeDomains",
    "manageTeams",
    "manageObjects",
    "manageAccessTokens",
    "manageConnections",
    "managePayments",
    "shareViews",
  ],
  member: [],
};

const ROLES: readonly Role[] = ["owner", "admin", "member"];

/** Whether someone with this role has p. A role www doesn't know has nothing. */
export function can(role: string, p: Permission): boolean {
  return Object.hasOwn(PERMISSIONS, role) && PERMISSIONS[role as Role].includes(p);
}

/**
 * Who has something on a page beyond being told who to ask: every member, owners and admins, or owners alone. Each
 * page of a workspace says its own, as the page decides it, so lists of places (the command palette) offer only
 * what's there for the person.
 */
export type Audience = "everyone" | "managers" | "owners";

/** Whether someone with this role is in a page's audience: no audience is everyone; a role unknown here is in none. */
export function reaches(role: string, who: Audience = "everyone"): boolean {
  if (who === "owners") {
    return role === "owner";
  }
  if (who === "managers") {
    return role === "owner" || role === "admin";
  }
  return Object.hasOwn(PERMISSIONS, role);
}

/** Whether someone with this role may give the role `to`, or change or remove someone who has `from`. */
export function canManage(role: string, from: string, to: string = from): boolean {
  return [from, to].every((r) => can(role, "manageMembers") && (r !== "owner" || can(role, "manageOwners")));
}

/**
 * The roles someone with `role` may give a member who has `from`: those they may manage, and, for themselves, any
 * below their own (stepping down needs no permission). In the order a menu lists them.
 */
export function rolesFor(role: string, from: string, self: boolean): Role[] {
  const rank = (r: string) => ROLES.indexOf(r as Role);
  return ROLES.filter((to) => to === from || canManage(role, from, to) || (self && rank(to) >= rank(from)));
}
