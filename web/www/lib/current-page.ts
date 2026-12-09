// Which of the site's links is the page you're on. Kept free of Next.js and React so node --test runs it as it is.

/**
 * Whether a link to href is the page at pathname, or the section it heads: /platform for /platform and for anything
 * under it (/platform/…), never for /platforms. Home is current only on itself. A link off the site (the docs, the
 * app) is never current here.
 */
export function isCurrentPage(pathname: string | null, href: string): boolean {
  if (pathname === null || !href.startsWith("/") || href.startsWith("//")) {
    return false;
  }
  const path = trimSlash(pathname);
  const target = trimSlash(href);
  return path === target || (target !== "/" && path.startsWith(`${target}/`));
}

/** The path without a trailing slash, but for the root's own. */
function trimSlash(path: string): string {
  return path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path;
}
