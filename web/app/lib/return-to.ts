// Where signing in goes back to: a page on the app that sent someone to sign in (the authorization page, for one),
// named in sign-in's address as ?return_to=. Anyone can write a link to sign-in with any return_to, so it's never
// followed as given: only a path on the app itself is, never another site, and never sign-in's own pages. Kept free of
// Next.js so node --test runs it as it is.

/** The query parameter a return path travels in. */
export const RETURN_TO = "return_to";

/** The longest return path kept: an authorization request's address, with its client's URL and challenge, fits. */
export const RETURN_TO_MAX_LENGTH = 4096;

// The pages where a session starts or ends: going back to one after signing in would loop, or sign them out again.
const accountPages = /^\/(?:login|signup)(?:[/?#]|$)/;

// Any origin works as the base: a path that resolves to another origin isn't a path on the app.
const base = "https://www.invalid";

/**
 * A return path that's safe to send someone to after signing in, or null. Only a path on the app: it starts with one
 * slash, never two (//elsewhere is another site) or a backslash (which browsers read as a slash), holds no control
 * characters or whitespace (which browsers strip, so "/\t/elsewhere" is //elsewhere), and still names the app once it's
 * resolved. It comes back as resolved (dot segments gone), so what's checked is what's followed.
 */
export function safeReturnTo(value: unknown): string | null {
  if (typeof value !== "string" || value.length === 0 || value.length > RETURN_TO_MAX_LENGTH) {
    return null;
  }
  if (!value.startsWith("/") || value.startsWith("//") || /[\\\s\p{Cc}]/u.test(value)) {
    return null;
  }
  let url: URL;
  try {
    url = new URL(value, base);
  } catch {
    return null;
  }
  if (url.origin !== base || url.username || url.password) {
    return null;
  }
  const path = url.pathname + url.search + url.hash;
  if (!path.startsWith("/") || path.startsWith("//") || accountPages.test(path)) {
    return null;
  }
  return path;
}

/** A page's address with a return path in its query, when there's a safe one; the page alone otherwise. */
export function withReturnTo(page: string, returnTo: unknown): string {
  const safe = safeReturnTo(returnTo);
  if (!safe) {
    return page;
  }
  return `${page}${page.includes("?") ? "&" : "?"}${RETURN_TO}=${encodeURIComponent(safe)}`;
}
