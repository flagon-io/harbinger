// Registered apps, their installations and the requests for them, as the API shows them, and how the app words and
// reads them. Kept free of Next.js so node --test runs it as it is.

import type { Scope } from "./tokens.ts";

/** A scope an app asks for, and why: what install and consent screens show. */
export type ScopeReason = { name: string; reason: string };

/** One of an app's versions, by its ID and number. */
export type AppVersionRef = { id: string; version: string };

/** A workspace's app as its owners and admins see it: what it asks for, as its draft has it, or its current version. */
export type App = {
  id: string;
  slug: string;
  name: string;
  description: string;
  homepage_url: string;
  /** the workspace that owns it */
  workspace_id: string;
  visibility: Visibility;
  status: "active" | "suspended";
  verified: boolean;
  client_id: string;
  redirect_uris: string[];
  oauth_scopes: ScopeReason[];
  installation_scopes: ScopeReason[];
  webhook_url: string;
  draft: AppVersionRef | null;
  current_version: AppVersionRef | null;
  created_at: string;
  updated_at: string;
};

export type Visibility = "private" | "public";

/** One of an app's versions (GET /apps/{appId}/versions). */
export type AppVersion = {
  id: string;
  version: string;
  state: "draft" | "published" | "retired";
  name: string;
  redirect_uris: string[];
  oauth_scopes: ScopeReason[];
  installation_scopes: ScopeReason[];
  webhook_url: string;
  created_at: string;
  published_at: string | null;
};

/** One of an app's client secrets: never the secret itself, only its hint. */
export type ClientSecret = { id: string; hint: string; created_at: string; last_used_at: string | null };

/** A client secret as it's made: the secret itself, this once. A replay leaves it out. */
export type NewClientSecret = ClientSecret & { secret?: string };

/** A scope an app asks of a workspace: why, in its words, and what it allows, in ours. */
export type InstallScope = { name: string; reason: string; description: string };

/** An app as someone deciding whether to install it sees it (GET /installable-apps). */
export type InstallableApp = {
  id: string;
  slug: string;
  name: string;
  description: string;
  homepage_url: string;
  /** the workspace that owns it */
  workspace_id: string;
  /** that workspace's name: who's behind the app */
  workspace_name: string;
  visibility: Visibility;
  verified: boolean;
  version: AppVersionRef;
  scopes: InstallScope[];
  events: string[];
  webhook_url: string;
};

/** The app an installation, or a request, is of. */
export type InstalledApp = {
  id: string;
  slug: string;
  name: string;
  verified: boolean;
  status: "active" | "suspended" | "deleted";
};

/** An app installed on a workspace. */
export type Installation = {
  id: string;
  app: InstalledApp;
  version: AppVersionRef;
  scopes: InstallScope[];
  events: string[];
  webhook_url: string;
  status: "active" | "suspended";
  installed_by: string;
  created_at: string;
  updated_at: string;
  suspended_at: string | null;
};

/** A request waiting for a workspace's owners or admins: a member's for an app, or a newer version's for more. */
export type InstallationRequest = {
  id: string;
  kind: "install" | "upgrade";
  app: InstalledApp;
  version: AppVersionRef;
  scopes: InstallScope[];
  added_scopes: string[];
  installation_id: string | null;
  requested_by: string | null;
  status: "pending" | "approved" | "declined";
  created_at: string;
};

/** The most redirect URIs an app may register (services/apps' MaxRedirectURIs). */
export const MAX_REDIRECT_URIS = 10;

/** The most client secrets that work at once: the one in use, and the one replacing it. */
export const MAX_CLIENT_SECRETS = 2;

/** The scopes an app may ask a person for, acting as them: those an OAuth access token may hold. */
export function oauthScopes(scopes: readonly Scope[]): Scope[] {
  return scopes.filter((s) => s.credentials.includes("oauth_access_token"));
}

/** The scopes an app may ask of a workspace it's installed on: workspace scopes alone, since it acts with no person. */
export function installationScopes(scopes: readonly Scope[]): Scope[] {
  return scopes.filter((s) => s.level === "workspace");
}

/** Where a workspace's apps' pages are: under its settings. */
export function appsBase(workspaceSlug: string): string {
  return `/${workspaceSlug}/settings/apps`;
}

/** Where an app stands: never published, published, or published with changes waiting in a draft. */
export function appState(app: Pick<App, "draft" | "current_version">): string {
  if (!app.current_version) {
    return "Not published";
  }
  return app.draft ? `Version ${app.current_version.version}, with changes` : `Version ${app.current_version.version}`;
}

/** Where an app may be installed: only on the workspace that owns it, or on any. */
export function visibilityLabel(visibility: Visibility): string {
  return visibility === "public" ? "Any workspace" : "Only on this workspace";
}

/**
 * Where a workspace installs an app (/apps/<slug>/install), once it can: published, active, and its current version
 * asking something of a workspace. Null otherwise.
 */
export function installLink(
  app: Pick<App, "slug" | "current_version" | "status">,
  versions: readonly Pick<AppVersion, "id" | "installation_scopes">[],
): string | null {
  const current = app.current_version && versions.find((v) => v.id === app.current_version?.id);
  return app.status === "active" && current && current.installation_scopes.length > 0
    ? `/apps/${encodeURIComponent(app.slug)}/install`
    : null;
}

/** The form field a scope's checkbox is, for a kind of scope (oauth, installation). */
export const scopeField = (kind: ScopeKind) => `${kind}_scopes`;
/** The form field a scope's reason is. */
export const reasonField = (kind: ScopeKind, scope: string) => `${kind}_reason:${scope}`;
export type ScopeKind = "oauth" | "installation";

/** An app's fields as a form sent them, as the API takes them (POST /apps, PATCH /apps/{appId}). */
export type AppBody = {
  name: string;
  description: string;
  homepage_url: string;
  redirect_uris: string[];
  oauth_scopes: ScopeReason[];
  installation_scopes: ScopeReason[];
  webhook_url: string;
  visibility: Visibility;
};

/**
 * What an app's form sent, as the API takes it: its texts trimmed, its redirect URIs those filled in, and each scope
 * ticked with its reason. A scope's reason is sent even when empty, for the API to say it's needed.
 */
export function appBody(form: FormData): AppBody {
  const text = (name: string) => {
    const v = form.get(name);
    return typeof v === "string" ? v.trim() : "";
  };
  const scopes = (kind: ScopeKind): ScopeReason[] =>
    form
      .getAll(scopeField(kind))
      .filter((s): s is string => typeof s === "string" && s !== "")
      .map((name) => ({ name, reason: text(reasonField(kind, name)) }));
  return {
    name: text("name"),
    description: text("description"),
    homepage_url: text("homepage_url"),
    redirect_uris: form
      .getAll("redirect_uris")
      .map((u) => (typeof u === "string" ? u.trim() : ""))
      .filter((u) => u !== ""),
    oauth_scopes: scopes("oauth"),
    installation_scopes: scopes("installation"),
    webhook_url: text("webhook_url"),
    visibility: text("visibility") === "public" ? "public" : "private",
  };
}

/**
 * The API's errors for an app's form, as the form shows them: a scope's reason (oauth_scopes.2.reason) on that scope's
 * own field, named by the scope rather than its place in what was sent, and anything else about a scope on its list,
 * saying which; a redirect URI's (redirect_uris.1) on the list, saying which URI. Everything else as it was.
 */
export function appErrors(errors: Record<string, string> | undefined, body: AppBody): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [field, message] of Object.entries(errors ?? {})) {
    const scope = /^(oauth|installation)_scopes\.(\d+)(?:\.(\w+))?$/.exec(field);
    const uri = /^redirect_uris\.(\d+)$/.exec(field);
    if (scope) {
      const kind = scope[1] as ScopeKind;
      const name = body[`${kind}_scopes`][Number(scope[2])]?.name;
      if (name !== undefined && scope[3] === "reason") {
        out[reasonField(kind, name)] ??= message;
      } else {
        out[scopeField(kind)] ??= name === undefined ? message : `${name}: ${message}`;
      }
    } else if (uri) {
      const sent = body.redirect_uris[Number(uri[1])];
      out.redirect_uris ??= sent === undefined ? message : `${sent}: ${message}`;
    } else {
      out[field] = message;
    }
  }
  return out;
}

/** Whether someone with this role in a workspace manages its apps and installs others': its owners and admins. */
export function managesApps(role: string): boolean {
  return role === "owner" || role === "admin";
}

/**
 * The workspaces of someone's an app may be installed on: any of them for a public app, only the one that owns it for
 * a private one. On each, an owner or admin installs it (managesApps) and a member asks them to.
 */
export function installChoices<W extends { id: string }>(
  app: Pick<InstallableApp, "visibility" | "workspace_id">,
  workspaces: readonly W[],
): W[] {
  return app.visibility === "public" ? [...workspaces] : workspaces.filter((w) => w.id === app.workspace_id);
}

/** A member's name, by their user ID, from the workspace's members, or a stand-in when they're no longer in it. */
export function memberName(
  members: readonly { id: string; name: string | null; email: string }[],
  id: string | null,
): string {
  const m = id === null ? undefined : members.find((member) => member.id === id);
  return m ? m.name || m.email : "Someone no longer in the workspace";
}
