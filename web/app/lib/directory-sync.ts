// Directory sync, as the API shows it (GET /workspaces/{id}/scim-tokens): the tokens a workspace's identity provider
// sends to its SCIM endpoint to add and remove its members, and that endpoint. Kept free of Next.js so node --test
// runs it as it is.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { within } from "./when.ts";

/** One of a workspace's directory sync tokens: never the token itself, only its hint. */
export type SCIMToken = {
  id: string;
  name: string;
  /** its prefix and last four characters: "hbd_…x7Qe" */
  hint: string;
  /** the workspace's SCIM endpoint, where the token works: what the provider is given as its base URL */
  base_url: string;
  /** the owner who made it, by user ID */
  created_by: string;
  created_at: string;
  last_used_at: string | null;
};

/** A token as it's made: the token itself, this once. A replay of the same Idempotency-Key leaves it out. */
export type NewSCIMToken = SCIMToken & { token?: string };

/** The most directory sync tokens a workspace may have at once. */
export const MAX_SCIM_TOKENS = 5;

/** The API's path of a workspace's directory sync tokens, or of one of them. */
export function scimTokensPath(workspaceId: string, id?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/scim-tokens`;
  return id === undefined ? base : `${base}/${encodeURIComponent(id)}`;
}

/** The API's path of a workspace's directory sync tests. */
export function scimTestsPath(workspaceId: string): string {
  return `/workspaces/${encodeURIComponent(workspaceId)}/scim-tests`;
}

/** The API's path of a workspace's recent directory sync requests: its last 50, from the last 30 days. */
export function scimRequestsPath(workspaceId: string): string {
  return `/workspaces/${encodeURIComponent(workspaceId)}/scim-requests`;
}

/** Whether an ID can be a directory sync token's, before it's put in a path. */
export function isSCIMTokenId(id: string): boolean {
  return isTypeId(idPrefixes.scimToken, id);
}

/**
 * The workspace's SCIM endpoint, to enter at its provider: as its tokens say it, or, while it has none, from the API's
 * public address (API_PUBLIC_URL), as the API writes it.
 */
export function scimBaseUrl(tokens: readonly Pick<SCIMToken, "base_url">[], apiOrigin: string, workspaceId: string) {
  return (
    tokens[0]?.base_url ?? `${apiOrigin.replace(/\/+$/, "")}/workspaces/${encodeURIComponent(workspaceId)}/scim/v2`
  );
}

/** When a token last brought a request, to the minute: "Last request received within the last hour", or none yet. */
export function lastRequest(at: string | null, now: number): string {
  return at ? `Last request received ${within(at, now)}` : "No request received yet";
}
