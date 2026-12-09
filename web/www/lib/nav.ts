// A workspace's navigation: what its sidebar lists, and which item is the page you're on. The core lists only what
// every workspace has; a module adds its own items, in its own words. Kept free of Next.js and React so node --test
// runs it as it is.

/** One place in a workspace's sidebar. Icon is whatever the sidebar draws: a component, for www's. */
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

/** The cookie the sidebar keeps its state in (shadcn's sidebar writes it): "false" once someone collapses it. */
export const SIDEBAR_COOKIE = "sidebar_state";

/** Whether the sidebar starts open: always, until someone collapses it. */
export function sidebarOpen(cookie: string | undefined): boolean {
  return cookie !== "false";
}
