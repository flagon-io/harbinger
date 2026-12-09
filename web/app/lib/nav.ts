// A workspace's navigation: what its sidebar lists, and which item is the page you're on. The core lists only what
// every workspace has; a module adds its own items, in its own words. Kept free of Next.js and React so node --test
// runs it as it is.

/** One place in a workspace's sidebar. Icon is whatever the sidebar draws: a component, for the app's. */
export type NavItem<Icon = unknown> = {
  /** Unique among the items, and stable: what a module calls it, never shown. */
  id: string;
  /** What the sidebar, its tooltip and the breadcrumb say. */
  label: string;
  /** Where it is, under the workspace's address: "" is the workspace's own page, "reports" is /<slug>/reports. */
  path: string;
  icon: Icon;
};

/** An item's address in one workspace. */
export function navHref(slug: string, path: string): string {
  return path === "" ? `/${slug}` : `/${slug}/${path}`;
}

/**
 * The item for the page at pathname, in the workspace at slug: the one whose address is the longest that the page's
 * starts with, whole segments only, so /<slug>/reports/2026 is under Reports. The workspace's own page ("") is only
 * itself, never everything under it. None when the page isn't under any item.
 */
export function activeNavItem<T extends Pick<NavItem, "path">>(
  items: readonly T[],
  slug: string,
  pathname: string,
): T | undefined {
  const base = `/${slug}`;
  if (pathname !== base && !pathname.startsWith(`${base}/`)) {
    return undefined;
  }
  const rest = pathname.slice(base.length).replace(/^\/+|\/+$/g, "");
  let best: T | undefined;
  for (const item of items) {
    const matches = item.path === "" ? rest === "" : rest === item.path || rest.startsWith(`${item.path}/`);
    if (matches && (best === undefined || item.path.length > best.path.length)) {
      best = item;
    }
  }
  return best;
}

/**
 * Where a sidebar's entry goes: a page under the workspace (path, as NavItem's, the one kind that can be the page
 * you're on), or a page of the docs (docs, such as /api/reference). Nothing else: a workspace's sidebar never points at
 * a person's own settings (/settings), which aren't the workspace's, nor anywhere else in the app outside it. The
 * account menu is the way to a person's own.
 */
export type NavDestination = { path: string } | { docs: string };

/** One row of a workspace's sidebar. Without `to`, it isn't built yet: listed, with Soon, going nowhere. */
export type NavEntry<Icon = unknown> = { id: string; label: string; icon: Icon; to?: NavDestination };

/** The sidebar's rows under a heading; the first group, the workspace's own, has none. */
export type NavGroup<Icon = unknown> = { id: string; label?: string; entries: readonly NavEntry<Icon>[] };

/**
 * An entry's address, from the workspace at slug; the docs' are on the docs' origin, and null where the install has no
 * docs (docs null), so the entry is left out.
 */
export function entryHref(to: NavDestination, slug: string, docs: string | null): string | null {
  if ("path" in to) {
    return navHref(slug, to.path);
  }
  return docs === null ? null : `${docs.replace(/\/+$/, "")}${to.docs}`;
}

/** The entries that are pages under the workspace, as NavItems: what can be the page you're on, and its breadcrumb. */
export function workspacePages<Icon>(groups: readonly NavGroup<Icon>[]): NavItem<Icon>[] {
  return groups.flatMap((g) =>
    g.entries.flatMap((e) =>
      e.to && "path" in e.to ? [{ id: e.id, label: e.label, path: e.to.path, icon: e.icon }] : [],
    ),
  );
}

/** The cookie the sidebar keeps its state in (shadcn's sidebar writes it): "false" once someone collapses it. */
export const SIDEBAR_COOKIE = "sidebar_state";

/** Whether the sidebar starts open: always, until someone collapses it. */
export function sidebarOpen(cookie: string | undefined): boolean {
  return cookie !== "false";
}
