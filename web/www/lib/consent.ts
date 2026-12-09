// What the consent page shows (docs/engineering/apps.md#consent), kept free of Next.js so node --test runs it as it
// is: what's asked, given the person's grant so far; which workspaces to offer; what an approval sends; and how the
// client is named.

/** The client, as the API names it for consent. */
export type ConsentClient = {
  name: string;
  client_id: string;
  /** the client_id's hostname when it's a URL, or empty */
  host: string;
  /** the redirect URI's hostname: the spec says consent must show it */
  redirect_host: string;
  verified: boolean;
  /** every redirect URI is loopback: any app on the device could be posing as it */
  loopback_only: boolean;
  source: string;
};

/** POST /authorization-requests' answer: a request kept for consent, or, refused, only where to send the browser. */
export type AuthorizationRequest = {
  id: string | null;
  redirect_to: string | null;
  client: ConsentClient | null;
  scopes: { name: string; granted: boolean }[];
  resource: string | null;
  grant: { workspace_mode: "all" | "selected"; workspaces: string[] } | null;
  expires_at: string | null;
};

/** A scope as the catalog (GET /scopes) describes it. */
export type CatalogScope = { name: string; description: string; level?: "user" | "workspace" };

/** A scope consent lists: its name, what it allows, and whether it acts on the person or in their workspaces. */
export type ListedScope = { name: string; description: string; level: "user" | "workspace" };

/**
 * What consent asks:
 *
 * - new: the person has no grant to the client. Everything asked for, and the workspaces to pick.
 * - more: the request asks for scopes the grant doesn't hold. Only those are listed; the workspaces it reaches are
 *   said, and more may be added.
 * - continue: the grant already covers it. One click to go on, since nothing is skipped for a client that isn't
 *   trusted.
 */
export type ConsentStep = "new" | "more" | "continue";

export type Consent = {
  step: ConsentStep;
  /** what's asked that the grant doesn't hold: everything, for a new grant */
  scopes: ListedScope[];
  /** what the grant already holds, of what's asked */
  held: ListedScope[];
  /**
   * Whether the browser goes straight back without asking: only a verified, registered client whose grant covers the
   * request. Never a metadata-document client, nor an unverified one.
   */
  skip: boolean;
};

/** What consent shows for a request the API kept. */
export function consentFor(request: AuthorizationRequest, catalog: readonly CatalogScope[]): Consent {
  const listed = (name: string): ListedScope => {
    const known = catalog.find((s) => s.name === name);
    return {
      name,
      description: known?.description ?? "",
      // A scope the catalog doesn't say the level of is taken to act in workspaces: the narrower claim.
      level: known?.level === "user" ? "user" : "workspace",
    };
  };
  const scopes = request.scopes.filter((s) => !request.grant || !s.granted).map((s) => listed(s.name));
  const held = request.grant ? request.scopes.filter((s) => s.granted).map((s) => listed(s.name)) : [];
  const step: ConsentStep = !request.grant ? "new" : scopes.length > 0 ? "more" : "continue";
  const client = request.client;
  const skip = step === "continue" && client !== null && client.verified && client.source !== "metadata_document";
  return { step, scopes, held, skip };
}

/** The workspaces consent offers to tick: all of the person's for a new grant; those it doesn't reach yet otherwise. */
export function offeredWorkspaces<W extends { id: string }>(
  mine: readonly W[],
  grant: AuthorizationRequest["grant"],
): W[] {
  if (grant?.workspace_mode === "all") {
    return [];
  }
  return mine.filter((w) => !grant?.workspaces.includes(w.id));
}

/** The workspaces a grant reaches now, of the person's: those they've left are reached no more. */
export function reachedWorkspaces<W extends { id: string }>(
  mine: readonly W[],
  grant: AuthorizationRequest["grant"],
): W[] {
  return grant?.workspace_mode === "selected" ? mine.filter((w) => grant.workspaces.includes(w.id)) : [];
}

/** The workspaces chosen on the page: every one of theirs, now and later, or those ticked. */
export type WorkspaceChoice = { all: boolean; picked: readonly string[] };

/** What POST /authorization-requests/{id}/decisions takes. */
export type DecisionBody =
  { decision: "deny" } | { decision: "approve"; workspace_mode: "all" | "selected"; workspaces?: string[] };

/**
 * The approval for a choice, or what's missing from it. A new grant needs a workspace, or all of them; a grant that
 * reaches some already may add none. A grant that reaches every workspace stays so.
 */
export function approval(
  choice: WorkspaceChoice,
  grant: AuthorizationRequest["grant"],
): { ok: true; body: DecisionBody } | { ok: false; problem: string } {
  if (choice.all || grant?.workspace_mode === "all") {
    return { ok: true, body: { decision: "approve", workspace_mode: "all" } };
  }
  const workspaces = [...new Set(choice.picked)];
  if (workspaces.length === 0 && !(grant && grant.workspaces.length > 0)) {
    return { ok: false, problem: "Choose at least one workspace, or all of them." };
  }
  return { ok: true, body: { decision: "approve", workspace_mode: "selected", workspaces } };
}

/**
 * The hostnames consent names the client by: the client_id's, and the redirect URI's when that differs, or when the
 * client_id isn't a URL (a registered client's ID names no host).
 */
export function clientHosts(client: ConsentClient): { host: string | null; redirectHost: string | null } {
  const host = client.host || null;
  const redirectHost = client.redirect_host && client.redirect_host !== client.host ? client.redirect_host : null;
  return { host, redirectHost };
}

/** The letters standing in for a client's logo, which isn't fetched: the first of its name's first two words. */
export function clientInitials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  return (
    words
      .slice(0, 2)
      .map((w) => Array.from(w)[0] ?? "")
      .join("")
      .toUpperCase() || "?"
  );
}

/** Names in a sentence: "A", "A and B", "A, B and C". */
export function sentenceOf(names: readonly string[]): string {
  return names.length <= 1 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}
