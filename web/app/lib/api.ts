import { cookies, headers as incomingHeaders } from "next/headers";
import { redirect } from "next/navigation";
import { connection } from "next/server";
import { cache } from "react";

import { requestIdHeader } from "@harbinger/config";
import { log } from "@harbinger/config/log";
import { clientSource, internalToken } from "@harbinger/config/origin";

import { apiCallFields, logsApiCalls } from "./api-log";
import type { SSOTestResult } from "./connection-checks";
import { apiOrigin } from "./api-origin";
import type { InstallableApp, Installation } from "./apps";
import { forwardedClient } from "./client-ip";
import {
  type Listing,
  type ListingCategory,
  type ListingRevision,
  listingsPath,
  type MarketplaceQuery,
} from "./marketplace";
import type { AIUsageMonth } from "./ai-usage";
import type { AIPolicy } from "./assistant";
import type { SetupPlan } from "./setup-plan";
import { ApiUnavailableError, settle, signedInUser, type Result } from "./result";
import { withReturnTo } from "./return-to";
import { SESSION_COOKIE, SESSION_REFUSED_PATH } from "./session";
import type { Grant, MemberAccess, Permission } from "./roles";
import type { Protocol } from "./sso";
import type { Scope } from "./tokens";
import { cursorOf } from "./when";
import { workspaceFound, workspaceFromList } from "./workspaces";

export type { Result };

// the app calls the API from its server alone, never the browser: on Fly the API is on the private network
// (API_ORIGIN), and the session's token never leaves the cookie for a script to read. the app is the API's
// backend-for-frontend; the API knows the caller only by the token sent as Authorization: Bearer, and where they are by
// the address the app forwards (client-ip.ts), which it believes only with the internal token the app sends.

/** One of someone's addresses: verified_at null while it waits for its code, when it neither signs in nor gets mail. */
export type Email = { id: string; email: string; is_primary: boolean; verified_at: string | null };

/**
 * One of someone's passkeys or security keys: a passkey syncs between their devices, a security key lives on one.
 * Never the key itself, which never leaves the device.
 */
export type Passkey = {
  id: string;
  name: string;
  kind: "passkey" | "security_key";
  created_at: string;
  last_used_at: string | null;
};

/** A passkey being added: its ID, which adding it names, and what the browser's navigator.credentials.create() takes. */
export type PasskeyRegistration = { id: string; expires_at: string; options: Record<string, unknown> };

export type User = {
  id: string;
  email: string;
  name: string | null;
  /** their picture, where anyone can see it, or null: shown as given, never made here */
  avatar_url: string | null;
  /** whether they have a password: without one they sign in by emailed codes, and setting one needs no current one */
  has_password: boolean;
  created_at: string;
  /** the verified ones, the primary first */
  emails: Email[];
};

export type Workspace = {
  id: string;
  slug: string;
  name: string;
  role: "owner" | "admin" | "member";
  created_at: string;
  /** its plan, where the install bills its workspaces; absent where it doesn't, and every workspace is unlimited */
  plan?: WorkspacePlan;
  /**
   * whether it requires its members to sign in through its single sign-on: until they have, in the last 24 hours,
   * everything in it answers 403 (lib/sso.ts)
   */
  sso_required: boolean;
  /**
   * its maximum token lifetime, in days, or null for none: a token made to work longer, or forever, is 403 in it, and
   * keeps working elsewhere. Its owners set it (Third-party access › Token lifetime).
   */
  max_token_lifetime_days: number | null;
  /** whether it holds sample data: a seeded workspace of made-up records, which the app labels "Sample data" */
  sample_data: boolean;
};

/** A plan as the API names it. */
export type PlanId = "free" | "pay_as_you_go";

/**
 * Where a workspace's plan stands: pending is Pay as you go chosen, its payment method not yet on file, with just enough
 * to add one until it is (its owner alone, nothing metered). complimentary is capacity the install's operators granted it without payment,
 * and complimentary_ends_at when that grant lapses (absent where it has no end).
 */
export type WorkspacePlan = {
  id: PlanId;
  status: "active" | "pending";
  complimentary?: "pay_as_you_go" | "unlimited";
  complimentary_ends_at?: string;
};

/** A plan the signed-in person may choose for a new workspace, or why not. */
export type PlanChoice = { id: PlanId; available: boolean; reason?: string; needs_payment_method: boolean };

/** A workspace's payment method, as its owners see it. */
export type PaymentMethod = { id: string; brand: string; last4: string };

/** One of a workspace's limits: its cap (null for none), and how much is in use where that's counted. */
export type LimitValue = { id: string; limit: number | null; used?: number };

/** One meter's month: its usage so far and at this pace by the month's end, in its raw measure. */
export type MeterMonth = {
  meter: string;
  name: string;
  unit: string;
  counted: boolean;
  note: string;
  used: number;
  projected: number;
  allowance: number;
};

/** One meter on Free, where its allowance is a ceiling. */
export type FreeMeter = { meter: string; left: number; over: number; paused: boolean; pauses_by_month_end: boolean };

/** One meter's line on a Pay as you go invoice, in US cents. */
export type InvoiceLine = { meter: string; used: number; allowance: number; past_allowance: number; cents: number };

/** A month's invoice on Pay as you go: max(fee, usage), the fee all of it usage credit. */
export type Invoice = {
  lines: InvoiceLine[];
  usage_cents: number;
  fee_cents: number;
  credit_cents: number;
  total_cents: number;
  capped: boolean;
};

/** A limit on a plan, and where the workspace stands: room is the enforcement's own check of one more. */
export type LimitMonth = {
  id: string;
  name: string;
  limit: number | null;
  used: number | null;
  room: boolean | null;
  enforced: boolean;
  note: string;
};

/**
 * A workspace's month (GET /workspaces/{id}/billing-periods/current), for its owners: where the install doesn't bill
 * (billing "off"), what it would cost, nothing charged; where it does, the month so far.
 */
export type BillingMonth = {
  billing: "off" | "on";
  period_start: string;
  period_end: string;
  as_of: string;
  plan: WorkspacePlan;
  meters: MeterMonth[];
  free: { meters: FreeMeter[]; limits: LimitMonth[] };
  pay_as_you_go: {
    minimum_usd: number;
    spend_cap_usd: number | null;
    so_far: Invoice;
    projected: Invoice;
    limits: LimitMonth[];
  };
};

/** Someone in a workspace, with what identity says of them, as everyone in it sees them. */
export type Member = {
  id: string;
  name: string | null;
  email: string;
  avatar_url: string | null;
  role: Workspace["role"];
  joined_at: string;
};

/** An invitation to a workspace waiting for its answer, as its owners and admins see it: to an address or an account. */
export type Invitation = {
  id: string;
  email: string | null;
  user_id: string | null;
  invitee_name: string | null;
  role: Workspace["role"];
  invited_by: string;
  invited_by_name: string | null;
  created_at: string;
  sent_at: string;
  expires_at: string;
};

/** A domain a workspace has added, and the DNS record that proves it: verified once the record was found. */
export type Domain = {
  id: string;
  /** As DNS has it: an internationalized domain in its xn-- form. */
  domain: string;
  /** As people write it: an internationalized domain in Unicode. */
  unicode: string;
  verified_at: string | null;
  checked_at: string | null;
  /** Verified, but its record not found by the checks since then. */
  failing_since: string | null;
  record: { type: "TXT"; name: string; value: string };
  /** Whether anyone with a verified address at it may join the workspace without an invitation: verified ones only. */
  joining_enabled: boolean;
  created_at: string;
};

/**
 * A workspace the caller may join without an invitation (GET /joinable-workspaces): one of their verified addresses is
 * at its verified domain open to joining.
 */
export type JoinableWorkspace = {
  id: string;
  slug: string;
  name: string;
  domain: string;
  unicode: string;
  domain_id: string;
};

/** How a connection proves itself at the provider's token endpoint: its client secret, or its own key. */
export type ClientAuthentication = "client_secret" | "private_key_jwt";

/** A SAML provider's settings: where it signs people in, the certificates it signs with (PEM), and when the first expires. */
export type SAMLSettings = { sso_url: string; certificates: string; certificates_expire_at: string };

/**
 * A workspace's identity provider's settings, as the API shows them: the issuer (OpenID Connect's issuer URL, or SAML's
 * entity ID), the client ID by OpenID Connect (null for SAML) and how it proves itself (client_secret for SAML), and
 * SAML's own (absent for OpenID Connect). Never the client secret, which is write-only.
 */
export type SSOSettings = {
  protocol: Protocol;
  issuer: string;
  client_id: string | null;
  client_authentication: ClientAuthentication;
  saml?: SAMLSettings;
};

/**
 * A workspace's single sign-on (GET /workspaces/{id}/sso-connection), as its owners and admins see it: the provider's
 * settings, what to register there (OpenID Connect's redirect URI, SAML's entity ID and ACS URL, the workspace's
 * own), when an owner last tested it and who (a user ID), whether it's required, settings saved on a required
 * connection waiting for a test (pending), the members who haven't signed in through it yet (user IDs), and how many
 * recovery codes the caller has left.
 */
export type SSOConnection = SSOSettings & {
  id: string;
  redirect_uri: string;
  /** Where its public key is published, while it proves itself by its key: to register at the provider. */
  jwks_uri: string | null;
  sp_entity_id: string;
  acs_url: string;
  tested_at: string | null;
  tested_by: string | null;
  /** the last test, passed or failed, check by check; null until one has run, and again once the settings change */
  last_test: SSOTestResult | null;
  required: boolean;
  pending?: SSOSettings | null;
  members_not_signed_in: string[];
  recovery_codes_left: number;
  created_at: string;
  updated_at: string;
};

/** A sign-in through single sign-on, started (POST /sso-sign-ins): where to send the browser, and its binding. */
export type SSOSignIn = { authorization_url: string; binding: string; expires_at: string };

/**
 * A sign-in through single sign-on, finished (POST /sso-callbacks): an owner's test, or a session (its token, shown
 * this once), and the workspace it was for.
 */
export type SSOCallback = {
  test: boolean;
  workspace_id: string;
  workspace_slug: string;
  token?: string;
  expires_at?: string;
  user?: User;
};

/** One of a workspace's teams, as every member sees it, with the caller's role in it (null: not in it). */
export type Team = {
  id: string;
  slug: string;
  name: string;
  description: string | null;
  /** the team it's in, or null: at the top. Its members hold what that team, and every team above it, grants. */
  parent_id: string | null;
  /** what it grants its members, and those of every team in it, by permission */
  grants: Grant[];
  member_count: number;
  role: TeamRole | null;
  created_at: string;
  /** for If-Match */
  version: number;
};

/** A role in a team: a maintainer changes it and chooses who's in it. */
export type TeamRole = "maintainer" | "member";

/** Someone in a team, with what identity says of them, and their role in the team. */
export type TeamMember = {
  id: string;
  name: string | null;
  email: string;
  avatar_url: string | null;
  role: TeamRole;
  added_at: string;
};

/** An invitation as the person it's for sees it: to what, as what, from whom, until when. */
export type MyInvitation = {
  id: string;
  workspace_id: string;
  workspace_name: string;
  workspace_slug: string;
  role: Workspace["role"];
  email: string | null;
  invited_by_name: string | null;
  invited_by_email: string | null;
  expires_at: string;
};

export type Session = { token: string; expires_at: string; user: User };

/** Whether the API answers its readiness probe within five seconds: the app's own /readyz asks, for the smoke test. */
export async function apiReady(): Promise<boolean> {
  try {
    const res = await fetch(apiOrigin() + "/readyz", { cache: "no-store", signal: AbortSignal.timeout(5000) });
    return res.ok;
  } catch {
    return false;
  }
}

/**
 * Calls the API as whoever's signed in, if anyone. Never cached: every answer depends on who's asking. Never throws:
 * when the API can't be reached or doesn't answer in time, the result says so (status 0), for the page to show.
 */
export async function api<T>(
  method: string,
  path: string,
  body?: unknown,
  extra: Record<string, string> = {},
): Promise<Result<T>> {
  return apiAs<T>((await cookies()).get(SESSION_COOKIE)?.value, method, path, body, extra);
}

/**
 * Calls the API with this session's token, whatever the cookie holds now: for the moment a session is swapped for a
 * new one (confirming it's you), when the old one is ended with its own token after the cookie has moved on.
 */
export async function apiAs<T>(
  token: string | undefined,
  method: string,
  path: string,
  body?: unknown,
  extra: Record<string, string> = {},
): Promise<Result<T>> {
  // A call is made for a request, never while a page is prerendered: its log line reads the clock, and its answer
  // depends on who's asking. Waiting for the request first keeps every page that calls it out of the static shell.
  await connection();
  const incoming = await incomingHeaders();
  const headers: Record<string, string> = {
    ...extra,
    Accept: "application/json",
    ...forwardedClient(incoming, clientSource(process.env), internalToken(process.env)),
  };
  if (body !== undefined) {
    // JSON, or the kind of it the caller names: a merge patch's application/merge-patch+json.
    headers["Content-Type"] = extra["Content-Type"] ?? "application/json";
  }
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  const startedAt = performance.now();
  let answer: Response | undefined;
  const res = await settle<T>(async () => {
    answer = await fetch(apiOrigin() + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    return answer;
  });
  if (logsApiCalls(process.env)) {
    log(
      "DEBUG",
      "called the API",
      apiCallFields({
        method,
        path,
        status: res.status,
        startedAt,
        endedAt: performance.now(),
        requestId: incoming.get(requestIdHeader) ?? undefined,
        apiRequestId: answer?.headers.get("Request-Id") ?? undefined,
      }),
    );
  }
  return res;
}

/**
 * Calls the API for a stream, as whoever's signed in: the assistant's reply, as server-sent events. The answer is
 * handed back as it comes, its body unread, for a route handler to pass on; the call's time limit is on its answer
 * starting, never on the stream, which runs as long as the reply does. null when the API couldn't be reached.
 */
export async function apiStream(path: string, body: unknown, signal: AbortSignal): Promise<Response | null> {
  await connection();
  const incoming = await incomingHeaders();
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  const headers: Record<string, string> = {
    Accept: "text/event-stream",
    "Content-Type": "application/json",
    ...forwardedClient(incoming, clientSource(process.env), internalToken(process.env)),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  // Up to 30 seconds for the answer to start; once it has, only the person leaving (signal) ends it.
  const starting = new AbortController();
  const timer = setTimeout(() => starting.abort(), 30_000);
  try {
    return await fetch(apiOrigin() + path, {
      method: "POST",
      headers,
      body: JSON.stringify(body),
      cache: "no-store",
      signal: AbortSignal.any([signal, starting.signal]),
    });
  } catch {
    return null;
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Asks the API for a file, as whoever's signed in: a report, as the type accept names (text/csv). The answer is handed
 * back as it came, for a route handler to pass on to download; null when the API couldn't be reached in time.
 */
export async function apiFile(path: string, accept: string): Promise<Response | null> {
  await connection();
  const incoming = await incomingHeaders();
  const token = (await cookies()).get(SESSION_COOKIE)?.value;
  const headers: Record<string, string> = {
    Accept: `${accept}, application/json;q=0.9`,
    ...forwardedClient(incoming, clientSource(process.env), internalToken(process.env)),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  try {
    return await fetch(apiOrigin() + path, { headers, cache: "no-store", signal: AbortSignal.timeout(30_000) });
  } catch {
    return null;
  }
}

// What a page asks the API for is asked once a request, however many of its parts (layouts, the page, its metadata)
// need it: each lookup below is wrapped in React's cache(), which lasts the request and no longer. Nothing is kept
// between requests: every answer depends on who's asking, and is read fresh.

/**
 * The moment the request is answered at, the same for every part of the page: what "last used within the last week"
 * is reckoned from. A server component is drawn once a request, so it's said there, never in the browser; and only
 * once the request has come (connection), never while a page is prerendered.
 */
export const requestTime = cache(async (): Promise<number> => {
  await connection();
  return Date.now();
});

/**
 * Who's signed in, or null when no one is: no session, or one the API no longer takes (401). Any other failure throws
 * ApiUnavailableError, for the page's error boundary: an API that's down mustn't look like being signed out.
 */
export const currentUser = cache(async (): Promise<User | null> => {
  if (!(await cookies()).has(SESSION_COOKIE)) {
    return null;
  }
  return signedInUser(await api<User>("GET", "/users/me"));
});

/**
 * Sends someone who isn't signed in to sign in: straight there without a session, or, when the API refused the one
 * they have, by way of SESSION_REFUSED_PATH, which clears it first. Signed in, they come back to returnTo, when it's a
 * path on www (lib/return-to.ts).
 */
export async function toSignIn(returnTo?: string): Promise<never> {
  redirect(withReturnTo((await cookies()).has(SESSION_COOKIE) ? SESSION_REFUSED_PATH : "/login", returnTo));
}

/** Every scope a credential can hold (GET /scopes, public): what each allows, and which credentials may hold it. */
export const scopeCatalog = cache(() => api<Scope[]>("GET", "/scopes?limit=100"));

// The signed-in person's workspaces, the first 100 (the most one page of a list holds), as the API answered.
const workspaceList = cache(() => api<Workspace[]>("GET", "/workspaces?limit=100"));

/**
 * The workspaces the signed-in person belongs to: the first 100. Throws ApiUnavailableError when the API can't say.
 */
export async function myWorkspaces(): Promise<Workspace[]> {
  const res = await workspaceList();
  if (!res.ok) {
    throw new ApiUnavailableError("/workspaces", res.status, res.requestId);
  }
  return res.data;
}

/**
 * The invitations waiting for the signed-in person, newest first, expired ones left out (GET /invitations): the first
 * 25, the most anyone shows at once. An empty list when the API can't say: an invitation is a way on, never something
 * a page waits for or fails without.
 */
export const myInvitations = cache(async (): Promise<MyInvitation[]> => {
  const res = await api<MyInvitation[]>("GET", "/invitations");
  return res.ok ? res.data : [];
});

/** The workspaces the caller may join at their verified addresses' domains (GET /joinable-workspaces): none on a miss. */
export const joinableWorkspaces = cache(async (): Promise<JoinableWorkspace[]> => {
  const res = await api<JoinableWorkspace[]>("GET", "/joinable-workspaces");
  return res.ok ? res.data : [];
});

/**
 * Whether a workspace that requires single sign-on turns this session away: everything under it answers 403 until
 * its member has signed in through it (lib/sso.ts). Asked of one call any member may make, its first member, and only
 * for a workspace whose answer says it requires it (sso_required), so other workspaces cost nothing more. Once a
 * request.
 */
export const ssoRefusesSession = cache(async (workspaceId: string): Promise<boolean> => {
  const res = await api<Member[]>("GET", `/workspaces/${encodeURIComponent(workspaceId)}/members?limit=1`);
  return res.status === 403;
});

/**
 * The provider's hosted page adding a payment method to the workspace (POST payment-method-setups), coming back to
 * returnPath on the app. For the workspace's owners; the API refuses anyone else.
 */
export function paymentMethodSetup(workspaceId: string, returnPath: string): Promise<Result<{ url: string }>> {
  return api<{ url: string }>("POST", `/workspaces/${encodeURIComponent(workspaceId)}/payment-method-setups`, {
    return_path: returnPath,
  });
}

/**
 * The plans the signed-in person may choose for a new workspace (GET /plans), each available or saying why not: none
 * where the install doesn't bill, which is how the app knows it doesn't. Throws ApiUnavailableError when the API can't
 * say, so not knowing is never taken for billing being off.
 */
export const planChoices = cache(async (): Promise<PlanChoice[]> => {
  const res = await api<PlanChoice[]>("GET", "/plans");
  if (!res.ok) {
    throw new ApiUnavailableError("/plans", res.status, res.requestId);
  }
  return res.data;
});

/**
 * The signed-in person's workspace at the app's address for it, /<slug>, or 404 when they have none there, so someone
 * else's is the same 404 as one that doesn't exist. Found in their list (workspaceFromList), which a workspace's
 * sidebar asks for anyway: the page costs one call to the API, not two. A slug not in it is asked for by itself
 * (GET /workspaces?slug=), which also finds a workspace by a slug it had in the last 90 days: then the workspace's
 * slug isn't the one asked for, and its pages redirect to it. The API addresses a workspace by its ID: what's in it
 * is at /workspaces/{id}/... .
 */
export const workspaceBySlug = cache(
  async (slug: string): Promise<Result<Workspace>> =>
    workspaceFromList(await workspaceList(), slug) ??
    workspaceFound(await api<Workspace[]>("GET", `/workspaces?slug=${encodeURIComponent(slug)}`), slug),
);

/** The workspace's AI policy: whether its members have the assistant (lib/assistant.ts). */
export const aiPolicy = cache((workspaceId: string) => api<AIPolicy>("GET", `/workspaces/${workspaceId}/ai-policy`));

/** What the workspace's AI used and cost this month, for its owners and admins: 403 for anyone else (lib/ai-usage.ts). */
export const aiUsageMonth = cache((workspaceId: string) =>
  api<AIUsageMonth>("GET", `/workspaces/${workspaceId}/ai-usage-periods/current`),
);

/** The workspace's setup plan, or 404 before one's saved (lib/setup-plan.ts). */
export const setupPlan = cache((workspaceId: string) => api<SetupPlan>("GET", `/workspaces/${workspaceId}/setup-plan`));

/**
 * Everything the workspace may add or has (GET /workspaces/{id}/available-apps), every page of it, in the API's order:
 * Each app's install screen and the overview read it. The first page that fails is the answer.
 */
export const availableApps = cache(async (workspaceId: string): Promise<Result<InstallableApp[]>> => {
  const all: InstallableApp[] = [];
  const page = (cursor?: string) =>
    `/workspaces/${workspaceId}/available-apps?limit=100${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`;
  let path: string | undefined = page();
  while (path) {
    const res: Result<InstallableApp[]> = await api<InstallableApp[]>("GET", path);
    if (!res.ok) {
      return res;
    }
    all.push(...res.data);
    const cursor = cursorOf(res.next);
    path = cursor ? page(cursor) : undefined;
  }
  return { ok: true, status: 200, data: all };
});

/** Every page of a list, from its first path, a hundred at a time, in the API's order. The first that fails is the answer. */
async function everyPage<T>(path: string): Promise<Result<T[]>> {
  const all: T[] = [];
  const page = (cursor?: string) =>
    `${path}${path.includes("?") ? "&" : "?"}limit=100${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`;
  let next: string | undefined = page();
  while (next) {
    const res: Result<T[]> = await api<T[]>("GET", next);
    if (!res.ok) {
      return res;
    }
    all.push(...res.data);
    const cursor = cursorOf(res.next);
    next = cursor ? page(cursor) : undefined;
  }
  return { ok: true, status: 200, data: all };
}

/**
 * Every permission a workspace's roles and teams may grant (GET /workspaces/{id}/permissions, every page): the
 * install's, and its installed apps' own. A restricted field's permissions aren't among them: they're granted by name.
 */
export const permissionCatalog = cache((workspaceId: string) =>
  everyPage<Permission>(`/workspaces/${workspaceId}/permissions`),
);

/** Every one of a workspace's teams (GET /workspaces/{id}/teams, every page): for their tree. */
export const allTeams = cache((workspaceId: string) => everyPage<Team>(`/workspaces/${workspaceId}/teams`));

/**
 * What a member may do, and from where (GET /workspaces/{id}/members/{memberId}/access): for the member themselves,
 * and anyone who may manage roles; anyone else is 403.
 */
export const memberAccess = cache((workspaceId: string, memberId: string) =>
  api<MemberAccess>(
    "GET",
    `/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(memberId)}/access`,
  ),
);

/**
 * One of a workspace's members, by their ID, from its list of members (GET /workspaces/{id}/members), a hundred at a
 * time until they're found: the API has no operation for one member. 404 when they aren't in it.
 */
export const workspaceMember = cache(async (workspaceId: string, memberId: string): Promise<Result<Member>> => {
  const page = (cursor?: string) =>
    `/workspaces/${workspaceId}/members?limit=100${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`;
  let path: string | undefined = page();
  while (path) {
    const res: Result<Member[]> = await api<Member[]>("GET", path);
    if (!res.ok) {
      return res;
    }
    const found = res.data.find((m) => m.id === memberId);
    if (found) {
      return { ok: true, status: 200, data: found };
    }
    const cursor = cursorOf(res.next);
    path = cursor ? page(cursor) : undefined;
  }
  return { ok: false, status: 404, error: { message: "There's no such member." } };
});

/**
 * Whether whoever's signed in holds a permission in a workspace, as the API compiles what they may do (their role's,
 * and their teams'): false when it can't say. For what a page offers; the API is the one that refuses.
 */
export async function signedInHolds(workspaceId: string, permission: string): Promise<boolean> {
  const user = await currentUser();
  if (!user) {
    return false;
  }
  const res = await memberAccess(workspaceId, user.id);
  return res.ok && res.data.grants.some((g) => g.permission === permission);
}

/** The install's categories (GET /listing-categories), each with how many published listings are in it. */
export const listingCategories = cache(() => api<ListingCategory[]>("GET", "/listing-categories"));

/**
 * The marketplace's listings for a view (GET /workspaces/{id}/listings): its search, category and filters, the first
 * hundred in the API's order, with next set when there are more.
 */
export function listings(workspaceId: string, query: Partial<MarketplaceQuery>): Promise<Result<Listing[]>> {
  return api<Listing[]>("GET", listingsPath(workspaceId, query));
}

/** The path of an app's listing revisions, in the workspace that owns it. */
export const listingRevisionsPath = (workspaceId: string, appId: string) =>
  `/workspaces/${encodeURIComponent(workspaceId)}/apps/${encodeURIComponent(appId)}/listing-revisions`;

/** An app's listing revisions, the newest first (GET .../listing-revisions), for its workspace's owners and admins. */
export function listingRevisions(workspaceId: string, appId: string): Promise<Result<ListingRevision[]>> {
  return api<ListingRevision[]>("GET", `${listingRevisionsPath(workspaceId, appId)}?limit=100`);
}
/**
 * The slugs of the apps the workspace has on (GET /workspaces/{id}/installations, every page): those installed and
 * active, whose pages its sidebar lists and whose operations the API answers. Foundation apps, which every workspace
 * has, are never installed, so never here. The first page that fails is the answer.
 */
export const installedApps = cache(async (workspaceId: string): Promise<Result<string[]>> => {
  const slugs: string[] = [];
  const page = (cursor?: string) =>
    `/workspaces/${workspaceId}/installations?limit=100${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`;
  let path: string | undefined = page();
  while (path) {
    const res: Result<Installation[]> = await api<Installation[]>("GET", path);
    if (!res.ok) {
      return res;
    }
    slugs.push(...res.data.filter((i) => i.status === "active" && i.app.status === "active").map((i) => i.app.slug));
    const cursor = cursorOf(res.next);
    path = cursor ? page(cursor) : undefined;
  }
  return { ok: true, status: 200, data: slugs };
});
