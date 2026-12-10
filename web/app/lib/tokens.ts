// Personal access tokens and the scopes they hold, as the API shows them, and how the app words them. Kept free of
// Next.js so node --test runs it as it is.

import { DAY, within } from "./when.ts";

/** One of the signed-in person's tokens (GET /personal-access-tokens): never the token itself, only its hint. */
export type PersonalAccessToken = {
  id: string;
  name: string;
  /** its prefix and last four characters: "hbp_…x7Qe" */
  hint: string;
  scopes: string[];
  created_at: string;
  expires_at: string | null;
  last_used_at: string | null;
};

/** A token as it's made (POST /personal-access-tokens): the token itself, this once. A replay leaves it out. */
export type NewPersonalAccessToken = PersonalAccessToken & { token?: string };

/**
 * A scope a credential can hold (GET /scopes): level says whether it acts on the person or inside a workspace, so an
 * app's grant bounds it by the workspaces picked.
 */
export type Scope = { name: string; description: string; credentials: string[]; level?: "user" | "workspace" };

/** The scopes a personal access token may hold, in the catalog's order. */
export function tokenScopes(scopes: readonly Scope[]): Scope[] {
  return scopes.filter((s) => s.credentials.includes("personal_access_token"));
}

/**
 * Scopes under their areas, the part of a name before its first colon (workspaces:read and workspaces:write are
 * workspaces'), the areas in the order each first appears.
 */
export function scopeAreas(scopes: readonly Scope[]): { area: string; scopes: Scope[] }[] {
  const areas = new Map<string, Scope[]>();
  for (const scope of scopes) {
    const area = scope.name.split(":")[0];
    areas.set(area, [...(areas.get(area) ?? []), scope]);
  }
  return [...areas].map(([area, inArea]) => ({ area, scopes: inArea }));
}

/** "Last used within the last week", or "Never used". */
export function lastUsed(at: string | null, now: number): string {
  return at ? `Last used ${within(at, now)}` : "Never used";
}

/** A token expiring within this many days is flagged. */
export const EXPIRES_SOON_DAYS = 7;

/** What a token's expiry needs saying: none set, past, soon (in how many days), or nothing yet. */
export type Expiry = { state: "never" } | { state: "expired" } | { state: "soon"; days: number } | { state: "later" };

export function expiryOf(at: string | null, now: number): Expiry {
  if (!at) {
    return { state: "never" };
  }
  const left = new Date(at).getTime() - now;
  if (left <= 0) {
    return { state: "expired" };
  }
  const days = Math.ceil(left / DAY);
  return days <= EXPIRES_SOON_DAYS ? { state: "soon", days } : { state: "later" };
}

/**
 * How long a new token works: a choice of days, or, last, none: until it's revoked, a risk the form warns of. The API
 * allows at most 366 days, and takes null, sent explicitly, for none.
 */
export const EXPIRATIONS = [
  { value: "7", days: 7, label: "7 days" },
  { value: "30", days: 30, label: "30 days" },
  { value: "60", days: 60, label: "60 days" },
  { value: "90", days: 90, label: "90 days" },
  { value: "365", days: 365, label: "1 year" },
  { value: "never", days: null, label: "No expiration" },
] as const;

/** The choice a new token starts with. */
export const DEFAULT_EXPIRATION = "30";

/** A choice of how long a new token works: EXPIRATIONS', or a workspace's maximum token lifetime (expirationsWithin). */
export type Expiration = { value: string; days: number | null; label: string };

/** The most days ahead the API lets a token expire, and so the longest a workspace's maximum token lifetime may be. */
export const MAX_EXPIRATION_DAYS = 366;

/**
 * When a token made at `now` with the expiration chosen stops working, as the API takes it, or null for one that works
 * until it's revoked ("never"). A choice is a whole number of days, 1 to MAX_EXPIRATION_DAYS: EXPIRATIONS' values, or
 * a workspace's maximum token lifetime, offered as its longest. Anything else is undefined: refused, never guessed.
 */
export function expiresAt(choice: string, now: number): string | null | undefined {
  if (choice === "never") {
    return null;
  }
  if (!/^[1-9][0-9]{0,2}$/.test(choice) || Number(choice) > MAX_EXPIRATION_DAYS) {
    return undefined;
  }
  return new Date(now + Number(choice) * DAY).toISOString();
}

/**
 * The expirations a new token may be made with where a workspace's maximum token lifetime is maxDays (null: none):
 * EXPIRATIONS' choices within it, then the lifetime itself when it isn't one of them, and never "No expiration", which
 * the policy refuses. With no policy, all of them.
 */
export function expirationsWithin(maxDays: number | null): Expiration[] {
  if (maxDays === null) {
    return [...EXPIRATIONS];
  }
  const within: Expiration[] = EXPIRATIONS.filter((e) => e.days !== null && e.days <= maxDays);
  if (!within.some((e) => e.days === maxDays)) {
    within.push({ value: String(maxDays), days: maxDays, label: maxDays === 1 ? "1 day" : `${maxDays} days` });
  }
  return within;
}

/** A workspace's maximum token lifetime, as a personal token's form weighs its choice against it. */
export type LifetimePolicy = { name: string; max_token_lifetime_days: number | null };

/**
 * The workspaces a personal token made with this expiration wouldn't reach: those whose maximum token lifetime is
 * shorter, or, for one that never expires, every one with a lifetime at all. It still works everywhere else.
 */
export function unreached<W extends LifetimePolicy>(workspaces: readonly W[], choice: string): W[] {
  const days = choice === "never" ? null : Number(choice);
  return workspaces.filter(
    (w) => w.max_token_lifetime_days !== null && (days === null || days > w.max_token_lifetime_days),
  );
}

/** The choice a new token starts with, of those offered: preferred if it's there, else the longest offered. */
export function startingExpiration(offered: readonly Expiration[], preferred: string): string {
  if (offered.some((e) => e.value === preferred)) {
    return preferred;
  }
  const dated = offered.filter((e) => e.days !== null);
  return (dated.at(-1) ?? offered[0]).value;
}
