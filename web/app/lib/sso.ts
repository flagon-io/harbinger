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
 * top-level navigation from elsewhere, which Lax allows), only to /sso, and gone once the sign-in has expired. A SAML
 * provider's post is cross-site, which Lax leaves without it: the app's own page posts its response on (SAML_FINISH_PATH).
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

/**
 * A workspace's SAML entity ID and ACS URL, one address, to register at its provider: the app's /sso/saml/<workspace
 * ID>, where the provider posts its response. The API says it too, once there's a connection; before that, the page
 * says it from here.
 */
export function samlServiceProviderUrl(appOrigin: string, workspaceId: string): string {
  return `${appOrigin.replace(/\/+$/, "")}/sso/saml/${encodeURIComponent(workspaceId)}`;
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

/** How single sign-on signs people in, as the API names it. */
export type Protocol = "oidc" | "saml";

/** A protocol's name, as people write it. */
export function protocolName(protocol: Protocol): string {
  return protocol === "saml" ? "SAML 2.0" : "OpenID Connect";
}

/** SAML certificates expiring within this many days are flagged: time to enter the next. */
export const CERTIFICATES_EXPIRE_SOON_DAYS = 30;

/** Whether a SAML provider's certificates have expired, expire soon, or later, at `now` (milliseconds). */
export function certificatesExpiry(expiresAt: string, now: number): "expired" | "soon" | "later" {
  const left = Date.parse(expiresAt) - now;
  if (left <= 0) {
    return "expired";
  }
  return left <= CERTIFICATES_EXPIRE_SOON_DAYS * 24 * 60 * 60 * 1000 ? "soon" : "later";
}

/**
 * The body saving a provider's settings (PUT /workspaces/{id}/sso-connection), from its form's fields (`field` reads
 * one): OpenID Connect's issuer URL, client ID, how the client proves itself, and, for a client secret, the secret,
 * sent only when one was typed, so leaving it blank keeps the one saved; or SAML's entity ID, single sign-on URL and
 * certificates, as they were pasted.
 */
export function ssoSettingsBody(field: (name: string) => string): Record<string, string> {
  const issuer = field("issuer").trim();
  if (field("protocol") === "saml") {
    return { protocol: "saml", issuer, sso_url: field("sso_url").trim(), certificates: field("certificates").trim() };
  }
  const method = field("client_authentication") === "private_key_jwt" ? "private_key_jwt" : "client_secret";
  const secret = method === "client_secret" ? field("client_secret") : "";
  return {
    protocol: "oidc",
    issuer,
    client_id: field("client_id").trim(),
    client_authentication: method,
    ...(secret.trim() === "" ? {} : { client_secret: secret }),
  };
}

/** What a callback says when there's no sign-in in this browser to finish: it expired, or began in another. */
export const SSO_EXPIRED =
  "Single sign-on didn't work: this sign-in expired, or was started in another browser. Start it again from here.";

/**
 * Where a SAML provider's response goes on from the workspace's ACS URL (/sso/saml/<workspace ID>): the app's own
 * address, posted to from the app's own page, so the cookies a cross-site post goes without come with it.
 */
export const SAML_FINISH_PATH = "/sso/saml/finish";

/** The most of a SAML provider's post the app reads, in bytes: its response, base64 and form-encoded, and the state. */
export const SAML_POST_MAX = 1 << 20;

/** The longest SAMLResponse the API takes, in characters, as it came (base64). */
export const SAML_RESPONSE_MAX = 262144;

/** The longest RelayState the API takes: the state its request carried. */
export const SAML_RELAY_STATE_MAX = 128;

/** Why a SAML provider's post isn't taken: it can't be read, or no sign-in here started it. */
export type SAMLPostProblem = "malformed" | "unsolicited";

/** A SAML provider's post (HTTP-POST binding), read: its response and the state it carries back, or what's wrong. */
export type SAMLPost =
  | { ok: true; samlResponse: string; relayState: string }
  | { ok: false; reason: "malformed" }
  | { ok: false; reason: "unsolicited"; samlResponse: string };

/**
 * The fields a SAML provider's post goes on with, from the ACS URL to SAML_FINISH_PATH: as they came when they can be
 * read, for the next step to finish it or say no sign-in here started it; both empty when they can't, for it to say
 * so.
 */
export function relayedFields(post: SAMLPost | null): { samlResponse: string; relayState: string } {
  if (post?.ok) {
    return { samlResponse: post.samlResponse, relayState: post.relayState };
  }
  return post?.reason === "unsolicited"
    ? { samlResponse: post.samlResponse, relayState: "" }
    : { samlResponse: "", relayState: "" };
}

/**
 * A SAML provider's post, from its form-encoded body: SAMLResponse and RelayState, each once and within what the API
 * takes. Without RelayState it's a sign-in the provider began on its own, which nothing here started, so it's never
 * taken.
 */
export function readSAMLPost(body: string): SAMLPost {
  const form = new URLSearchParams(body);
  const responses = form.getAll("SAMLResponse");
  const states = form.getAll("RelayState");
  if (responses.length !== 1 || states.length > 1) {
    return { ok: false, reason: "malformed" };
  }
  const samlResponse = responses[0];
  const relayState = states[0] ?? "";
  if (samlResponse === "" || samlResponse.length > SAML_RESPONSE_MAX || relayState.length > SAML_RELAY_STATE_MAX) {
    return { ok: false, reason: "malformed" };
  }
  if (relayState === "") {
    return { ok: false, reason: "unsolicited", samlResponse };
  }
  return { ok: true, samlResponse, relayState };
}

/**
 * A post's form-encoded body, as text, read no further than `max` bytes: null when it's another type, or longer, so a
 * post past what the API takes is never read whole.
 */
export async function readFormBody(request: Request, max = SAML_POST_MAX): Promise<string | null> {
  const type = (request.headers.get("content-type") ?? "").split(";")[0].trim().toLowerCase();
  if (type !== "application/x-www-form-urlencoded" || !request.body) {
    return null;
  }
  const declared = Number(request.headers.get("content-length") ?? "0");
  if (declared > max) {
    return null;
  }
  const reader = request.body.getReader();
  const decoder = new TextDecoder();
  let size = 0;
  let text = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      return text + decoder.decode();
    }
    size += value.byteLength;
    if (size > max) {
      await reader.cancel();
      return null;
    }
    text += decoder.decode(value, { stream: true });
  }
}

/** What the page says when the provider's post isn't one the app takes. */
export function samlRefusal(reason: SAMLPostProblem): string {
  return reason === "unsolicited"
    ? "Single sign-on didn't work: a sign-in started at your identity provider isn't taken. Start it from here instead."
    : "Single sign-on didn't work (provider): your identity provider's response couldn't be read. Try again.";
}

/** Text made safe to put in HTML: inside an element, or inside an attribute's double quotes. */
export function escapeHTML(s: string): string {
  return s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
}

/**
 * The page a SAML provider's post is answered with: a form posting the same two fields on to SAML_FINISH_PATH at once,
 * by a script carrying the response's nonce, or by a button where scripts don't run. Every value is escaped.
 */
export function samlRelayPage(fields: { samlResponse: string; relayState: string }, nonce: string): string {
  return [
    "<!doctype html>",
    '<html lang="en">',
    '<head><meta charset="utf-8"><meta name="robots" content="noindex"><title>Signing you in</title></head>',
    "<body>",
    `<form id="saml" method="post" action="${SAML_FINISH_PATH}">`,
    `<input type="hidden" name="SAMLResponse" value="${escapeHTML(fields.samlResponse)}">`,
    `<input type="hidden" name="RelayState" value="${escapeHTML(fields.relayState)}">`,
    "<noscript><p>Your identity provider has answered. Continue to finish signing in.</p>",
    '<button type="submit">Continue</button></noscript>',
    "</form>",
    `<script nonce="${escapeHTML(nonce)}">document.getElementById("saml").submit();</script>`,
    "</body>",
    "</html>",
    "",
  ].join("\n");
}

/**
 * Whether a post came from the app's own pages: the browser's Sec-Fetch-Site says same-origin, or, from a browser that
 * sends none, its Origin is the app's. A post from anywhere else is refused before anything is read or spent.
 */
export function postedFromApp(headers: Pick<Headers, "get">, appOrigin: string): boolean {
  const site = headers.get("sec-fetch-site");
  if (site !== null) {
    return site === "same-origin";
  }
  return headers.get("origin") === new URL(appOrigin).origin;
}
