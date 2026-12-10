// The apps a person has authorized to act as them, and those a workspace's members have let into it, as the API shows
// them (GET /authorized-apps, GET /workspaces/{id}/authorized-apps), and how the app words them. Kept free of Next.js
// so node --test runs it as it is.

/** The app an authorization is for: its own claim of a name, unless verified, and who publishes it. */
export type GrantedApp = {
  id: string;
  name: string;
  client_id: string;
  /** the client_id's hostname when it's a URL, or empty: who publishes it */
  host: string;
  verified: boolean;
  source: "first_party" | "metadata_document" | "registered";
};

/** An app the signed-in person has authorized to act as them. */
export type AuthorizedApp = {
  id: string;
  app: GrantedApp;
  scopes: string[];
  /** every workspace of theirs, now and later (all), or those in workspaces (selected) */
  workspace_mode: "all" | "selected";
  workspaces: string[];
  created_at: string;
  last_used_at: string | null;
};

/** A server an app signs in to, as the API names it: the REST API, or the MCP server. */
export type AppServer = "api" | "mcp";

/** A member's authorization of an app that reaches a workspace, as its owners and admins see it. */
export type WorkspaceAuthorizedApp = {
  id: string;
  app: GrantedApp;
  member: { id: string; name: string | null; email: string; avatar_url: string | null };
  scopes: string[];
  workspace_mode: "all" | "selected";
  created_at: string;
  last_used_at: string | null;
  /** the servers it has signed in to as them, A to Z: none until it first does */
  resources: AppServer[];
};

/**
 * The API's path of the apps reaching a workspace (GET /workspaces/{id}/authorized-apps), up to 100 a page, from the
 * start or at a page's cursor: every one, or only those that have signed in to a server (`mcp`: its AI agents and
 * other MCP clients).
 */
export function workspaceAppsPath(workspaceId: string, cursor: string | string[] | undefined, server?: AppServer) {
  const q = new URLSearchParams({ limit: "100" });
  if (server) {
    q.set("resource", server);
  }
  if (typeof cursor === "string" && cursor !== "") {
    q.set("cursor", cursor);
  }
  return `/workspaces/${encodeURIComponent(workspaceId)}/authorized-apps?${q}`;
}

/** The orders a person's apps can be listed in, as the API names them, the default first. */
export const APP_SORTS = [
  { value: "granted", label: "Recently authorized" },
  { value: "last_used", label: "Recently used" },
  { value: "name", label: "Name" },
] as const;

export type AppSort = (typeof APP_SORTS)[number]["value"];

/** The order a page's ?sort= asks for: one of APP_SORTS, or the default for anything else. */
export function sortOf(param: string | string[] | undefined): AppSort {
  return APP_SORTS.find((s) => s.value === param)?.value ?? "granted";
}

/** The list's path at the API: up to 100 in the order asked, from the start or at a page's cursor. */
export function appsPath(sort: AppSort, cursor: string | string[] | undefined): string {
  const q = new URLSearchParams({ limit: "100", sort });
  if (typeof cursor === "string" && cursor !== "") {
    q.set("cursor", cursor);
  }
  return `/authorized-apps?${q}`;
}

/** The page's own address, in the order asked: where the sort's links and the pager go. */
export function appsPage(sort: AppSort): string {
  return sort === "granted" ? "/settings/applications" : `/settings/applications?sort=${sort}`;
}

/** How many apps the person has authorized, when the list fits a page; otherwise only that there are many. */
export function authorizedCount(count: number, more: boolean): string {
  if (more) {
    return "You've authorized more than 100 apps to act as you.";
  }
  if (count === 0) {
    return "You haven't authorized any app to act as you.";
  }
  return `You've authorized ${count === 1 ? "1 app" : `${count} apps`} to act as you.`;
}

/** Who publishes an app, as a row's line says it: its host, or Harbinger's own for a first-party client. */
export function publisher(app: GrantedApp): string {
  if (app.source === "first_party") {
    return "Harbinger";
  }
  return app.host || app.client_id;
}

/**
 * The workspaces an authorization reaches, by name, from the person's own (id and name): every one, or those picked
 * that they're still in. A workspace the list doesn't have (they're in more than it holds) is counted, not named.
 */
export function reachOf(
  authorized: Pick<AuthorizedApp, "workspace_mode" | "workspaces">,
  mine: readonly { id: string; name: string }[],
): { all: boolean; names: string[]; unnamed: number } {
  if (authorized.workspace_mode === "all") {
    return { all: true, names: mine.map((w) => w.name), unnamed: 0 };
  }
  const names: string[] = [];
  let unnamed = 0;
  for (const id of authorized.workspaces) {
    const w = mine.find((m) => m.id === id);
    if (w) {
      names.push(w.name);
    } else {
      unnamed++;
    }
  }
  return { all: false, names, unnamed };
}

/** A reach in words, for a row's line: "All your workspaces", "Acme Supply", "Acme Supply and 2 more". */
export function reachWords(reach: ReturnType<typeof reachOf>): string {
  if (reach.all) {
    return "All your workspaces";
  }
  const total = reach.names.length + reach.unnamed;
  if (total === 0) {
    return "No workspace";
  }
  if (reach.names.length === 0) {
    return total === 1 ? "1 workspace" : `${total} workspaces`;
  }
  const rest = total - 1;
  return rest === 0 ? reach.names[0] : `${reach.names[0]} and ${rest} more`;
}

/**
 * The workspaces an authorization keeps when one is taken from it, by ID, as PATCH /authorized-apps/{id} takes them:
 * those it reaches but that one, or, reaching every workspace, the person's others. Empty when it would keep none:
 * revoke it instead.
 */
export function keptWorkspaces(
  authorized: Pick<AuthorizedApp, "workspace_mode" | "workspaces">,
  mine: readonly { id: string }[],
  removing: string,
): string[] {
  const from = authorized.workspace_mode === "all" ? mine.map((w) => w.id) : authorized.workspaces;
  return from.filter((id) => id !== removing);
}

/** A member as a workspace's list names them: their name, or their address until they give one. */
export function memberName(member: WorkspaceAuthorizedApp["member"]): string {
  return member.name ?? member.email;
}

/**
 * A workspace's authorizations by app, in the API's order (by app name, each app's together), each app once with
 * the members who authorized it.
 */
export function byApp(
  list: readonly WorkspaceAuthorizedApp[],
): { app: GrantedApp; grants: WorkspaceAuthorizedApp[] }[] {
  const out: { app: GrantedApp; grants: WorkspaceAuthorizedApp[] }[] = [];
  for (const grant of list) {
    const last = out.at(-1);
    if (last && last.app.id === grant.app.id) {
      last.grants.push(grant);
    } else {
      out.push({ app: grant.app, grants: [grant] });
    }
  }
  return out;
}

/** The latest moment any of grants was used, or null when none ever was. */
export function lastUsedOf(grants: readonly { last_used_at: string | null }[]): string | null {
  let latest: string | null = null;
  for (const g of grants) {
    if (g.last_used_at && (!latest || new Date(g.last_used_at) > new Date(latest))) {
      latest = g.last_used_at;
    }
  }
  return latest;
}
