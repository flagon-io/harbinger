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

/**
 * When a token made at `now` with the expiration chosen (EXPIRATIONS' value) stops working, as the API takes it, or
 * null for one that works until it's revoked. A value that isn't a choice is undefined: refused, never guessed.
 */
export function expiresAt(choice: string, now: number): string | null | undefined {
  const expiration = EXPIRATIONS.find((e) => e.value === choice);
  if (!expiration) {
    return undefined;
  }
  return expiration.days === null ? null : new Date(now + expiration.days * DAY).toISOString();
}
