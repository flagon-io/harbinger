// A workspace's access tokens, as the API shows them (GET /workspaces/{id}/access-tokens), and how the app words them:
// tokens that act as the workspace itself, never as any person. Kept free of Next.js so node --test runs it as it is.

import { EXPIRATIONS, type Scope } from "./tokens.ts";
import { DAY } from "./when.ts";

/** The credential a workspace access token is, as GET /scopes names it among a scope's credentials. */
export const WORKSPACE_TOKEN_CREDENTIAL = "workspace_access_token";

/** One of a workspace's tokens: never the token itself, only its hint. */
export type WorkspaceAccessToken = {
  id: string;
  name: string;
  /** its prefix and last four characters: "hbw_…x7Qe" */
  hint: string;
  scopes: string[];
  created_at: string;
  /** always set: a workspace's token always expires */
  expires_at: string;
  last_used_at: string | null;
  /** who made it, for the record: the token never acts as them */
  created_by: string | null;
  created_by_name: string | null;
};

/** A token as it's made: the token itself, this once. A replay of the same Idempotency-Key leaves it out. */
export type NewWorkspaceAccessToken = WorkspaceAccessToken & { token?: string };

/** The scopes a workspace access token may hold, in the catalog's order: workspace scopes alone, never a person's. */
export function workspaceTokenScopes(scopes: readonly Scope[]): Scope[] {
  return scopes.filter((s) => s.credentials.includes(WORKSPACE_TOKEN_CREDENTIAL));
}

/** What a workspace token's scopes are, above them in its form. */
export const WORKSPACE_SCOPES_DESCRIPTION =
  "What this token may do in the workspace, as the workspace. Choose only what it needs.";

/** How long a new workspace token works: a personal token's choices, but never none. The API allows 366 days. */
export const WORKSPACE_TOKEN_EXPIRATIONS = EXPIRATIONS.filter(
  (e): e is Extract<(typeof EXPIRATIONS)[number], { days: number }> => e.days !== null,
);

/** The choice a new workspace token starts with. */
export const DEFAULT_WORKSPACE_TOKEN_EXPIRATION = "90";

/**
 * When a workspace token made at `now` with the expiration chosen stops working, as the API takes it. A value that
 * isn't a choice, "never" among them, is undefined: refused, never guessed.
 */
export function workspaceTokenExpiresAt(choice: string, now: number): string | undefined {
  const expiration = WORKSPACE_TOKEN_EXPIRATIONS.find((e) => e.value === choice);
  return expiration && new Date(now + expiration.days * DAY).toISOString();
}

/** The app's page of a workspace's tokens, at its slug: /acme/settings/access-tokens. */
export function accessTokensHref(slug: string): string {
  return `/${slug}/settings/access-tokens`;
}

/** The app's page of one of a workspace's tokens. */
export function accessTokenHref(slug: string, id: string): string {
  return `${accessTokensHref(slug)}/${encodeURIComponent(id)}`;
}

/** The API's path of a workspace's tokens, or of one of them. */
export function accessTokensPath(workspaceId: string, id?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/access-tokens`;
  return id === undefined ? base : `${base}/${encodeURIComponent(id)}`;
}

/** Who made a token, for its row: their name, or "someone" when it can't be told. */
export function madeBy(t: Pick<WorkspaceAccessToken, "created_by_name">): string {
  return t.created_by_name ?? "someone";
}
