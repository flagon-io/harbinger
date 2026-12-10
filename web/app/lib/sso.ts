// Single sign-on, as the app carries it between the browser, the API and the identity provider: the cookie binding a
// sign-in to the browser that started it, where the browser goes once it's done, and how a refusal is worded. The
// API does the protocol (docs/engineering/single-sign-on.md); the app only passes the browser along. Kept free of
// Next.js so node --test runs it as it is.

/**
 * The cookie holding a sign-in's binding (POST /sso-sign-ins answers it) while the browser is at the provider: sent
 * back with the callback, so a callback finishes only in the browser that started it. Only /sso's handlers read it.
 */
export const SSO_BINDING_COOKIE = "sso_binding";

/** How long a sign-in lasts at the API, in seconds: the binding's cookie lasts as long. */
export const SSO_SIGN_IN_LIFETIME = 10 * 60;

/**
 * The binding cookie's attributes: never readable by the page's scripts, sent on the provider's redirect back (a
 * top-level navigation from elsewhere, which Lax allows), only to /sso, and gone once the sign-in has expired.
 */
export function bindingCookie(maxAge = SSO_SIGN_IN_LIFETIME) {
  return { httpOnly: true, secure: true, sameSite: "lax" as const, path: "/sso", maxAge };
}

/**
 * The cookie carrying why single sign-on failed from the callback to the page that says so (/sso, or the workspace's
 * Authentication security page for a test), for a minute: the API's own words, never put in an address, where anyone
 * could write a link with words of their own. A page shows it only when its address says something failed (?sso=).
 */
export const SSO_NOTICE_COOKIE = "sso_notice";

/** The notice cookie's attributes: HttpOnly, read on the server alone, for a minute. */
export function noticeCookie(maxAge = 60) {
  return { httpOnly: true, secure: true, sameSite: "lax" as const, path: "/", maxAge };
}

/** What the binding cookie holds: the binding, and, for an owner's test, the workspace's slug to go back to. */
export type BindingCookie = { binding: string; test?: string };

/** A workspace's slug, as the API takes one: what's safe to put at the start of a path. */
const slugShape = /^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$/;

/** The binding cookie's value: `sign-in.<binding>`, or `test.<slug>.<binding>` for an owner's test. */
export function bindingValue(cookie: BindingCookie): string {
  return cookie.test === undefined ? `sign-in.${cookie.binding}` : `test.${cookie.test}.${cookie.binding}`;
}

/** The binding cookie read back, or null when it isn't one the app wrote. */
export function readBinding(value: string | undefined): BindingCookie | null {
  if (!value) {
    return null;
  }
  if (value.startsWith("sign-in.")) {
    const binding = value.slice("sign-in.".length);
    return binding ? { binding } : null;
  }
  const match = /^test\.([^.]+)\.(.+)$/.exec(value);
  if (!match || !slugShape.test(match[1])) {
    return null;
  }
  return { binding: match[2], test: match[1] };
}

/**
 * The redirect URI to register at the provider, from the app's own address (APP_PUBLIC_URL): one for every workspace.
 * The API says it too, once there's a connection; before that, the page says it from here.
 */
export function ssoRedirectUri(appOrigin: string): string {
  return `${appOrigin.replace(/\/+$/, "")}/sso/callback`;
}

/** The query a page is sent back with: ?sso=tested after a test worked, ?sso=failed when single sign-on didn't. */
export const SSO_QUERY = "sso";

/** Where a workspace's Authentication security page is. */
export function securityPath(slug: string): string {
  return `/${slug}/settings/security`;
}

/**
 * Where the browser goes once the callback is done: a test, back to the workspace's Authentication security page,
 * saying it worked; a sign-in, to the workspace it was for, or home when the API names none the app can go to.
 */
export function afterCallback(answer: { test: boolean; workspace_slug: string }): string {
  const slug = slugShape.test(answer.workspace_slug) ? answer.workspace_slug : null;
  if (answer.test) {
    return slug ? `${securityPath(slug)}?${SSO_QUERY}=tested` : "/";
  }
  return slug ? `/${slug}` : "/";
}

/** Where the browser goes when single sign-on failed: the page that says so, by the binding it started with. */
export function afterFailure(cookie: BindingCookie | null): string {
  return cookie?.test ? `${securityPath(cookie.test)}?${SSO_QUERY}=failed` : `/sso?${SSO_QUERY}=failed`;
}

/** What /sso says when it's sent there with nothing more to say: the notice has gone, or never came. */
export const SSO_FAILED = "Single sign-on didn't sign you in. Try again, or sign in another way.";

/**
 * What the provider's refusal (its `error`, on the redirect back) says, in our words: never its own description, which
 * anyone can put in a link. Someone who declined, or whose provider wouldn't let them in, is told as much.
 */
export function providerRefusal(error: string): string {
  switch (error) {
    case "access_denied":
      return "Single sign-on didn't work (provider): your identity provider didn't let you in, or you declined.";
    case "login_required":
    case "interaction_required":
    case "consent_required":
    case "account_selection_required":
      return "Single sign-on didn't work (provider): your identity provider needs you to sign in there first.";
    case "temporarily_unavailable":
    case "server_error":
      return "Single sign-on didn't work (provider): your identity provider couldn't answer just now. Try again in a moment.";
    default:
      return "Single sign-on didn't work (provider): your identity provider refused the sign-in.";
  }
}

/** Whether an answer under a workspace is its single sign-on turning the session away: 403 where it's required. */
export function ssoRefused(workspace: { sso_required: boolean }, status: number): boolean {
  return workspace.sso_required && status === 403;
}

/** Whether a slug can be a workspace's: what /sso/<slug> starts single sign-on for. */
export function isSlug(slug: string): boolean {
  return slugShape.test(slug);
}

/** The recovery codes as a text file: what they're for and how they're used, then one a line. */
export function recoveryCodesText(workspace: { name: string; slug: string }, codes: readonly string[]): string {
  return [
    `Harbinger recovery codes for ${workspace.name} (${workspace.slug})`,
    "",
    "Each code works once. Should single sign-on fail, sign in with your password or an emailed code, then enter one",
    "where the workspace asks you to sign in through single sign-on: you'll have an hour to fix it.",
    "Making new codes replaces these.",
    "",
    ...codes,
    "",
  ].join("\n");
}

/** The recovery codes' file name. */
export function recoveryCodesFileName(slug: string): string {
  return `harbinger-recovery-codes-${slug}.txt`;
}

/**
 * Whether what's typed in the sign-in page's address field is worth asking about single sign-on: something before an
 * @, and a domain of two labels or more after it. The API decides; this only keeps the page from asking at every key.
 */
export function looksLikeAddress(email: string): boolean {
  return /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/.test(email.trim());
}

/** The domain of an address, lowercase, as the sign-in page remembers what it asked: "" for none. */
export function addressDomain(email: string): string {
  const trimmed = email.trim();
  const at = trimmed.lastIndexOf("@");
  return at < 0 ? "" : trimmed.slice(at + 1).toLowerCase();
}
