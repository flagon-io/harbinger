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
  /** the workspace that owns it, or null for one of Harbinger's own */
  workspace_id: string | null;
  /** that workspace's name: who's behind the app; empty for one of Harbinger's own */
  workspace_name: string;
  /** one of Harbinger's own apps, from its repository, which every install has */
  by_harbinger: boolean;
  kind: AppKind;
  /** a foundation app: every workspace has it, and it's never installed or removed */
  included: boolean;
  /** for one of Harbinger's own, the official catalog's area */
  area: string;
  /** for one of Harbinger's own, how far along it is; empty for anyone else's */
  progress: "" | "in-development" | "planned";
  /** the apps it builds on: foundation apps, which every workspace has, and those it brings */
  requires: RequiredApp[];
  /** the version of the configuration it installs as data, or null for none */
  configuration_version: number | null;
  visibility: Visibility;
  verified: boolean;
  version: AppVersionRef;
  scopes: InstallScope[];
  /** the tools its version adds to the MCP server, which installing accepts */
  tools: ToolSummary[];
  events: string[];
  webhook_url: string;
  /** in a workspace's list (GET /workspaces/{id}/available-apps), its installation there, or null */
  installation_id: string | null;
  /** in a workspace's list, the names of its installed apps that build on it */
  used_by: string[];
  /** who it's for, what installing it adds, and its tags; null for an app with no listing */
  listing: AppListing | null;
};

/** What a workspace reads before installing an app: its description is its purpose, in a line. */
export type AppListing = {
  audience: string;
  objects: string[];
  pages: string[];
  tags: { activities: string[]; sizes: string[]; sells: string[] };
};

/** app; bundle: apps put together for a kind of business; or foundation: included in every workspace. */
export type AppKind = "app" | "bundle" | "foundation";

/** An app another builds on: a foundation app, which every workspace has, or one installed with it. */
export type RequiredApp = { slug: string; name: string; foundation: boolean; scopes: InstallScope[] };

/** The app an installation, or a request, is of. */
export type InstalledApp = {
  id: string;
  slug: string;
  name: string;
  verified: boolean;
  status: "active" | "suspended" | "deleted";
  by_harbinger: boolean;
  kind: AppKind;
};

/** A tool an app adds to the MCP server, which a person's token holding its scopes may call. */
export type ToolSummary = {
  name: string;
  description: string;
  /** where Harbinger sends a call to it: the app's own servers */
  url: string;
  scopes: string[];
};

/** An app installed on a workspace. */
export type Installation = {
  id: string;
  app: InstalledApp;
  version: AppVersionRef;
  scopes: InstallScope[];
  /** the tools the version accepted adds to the MCP server */
  tools: ToolSummary[];
  events: string[];
  webhook_url: string;
  status: "active" | "suspended";
  installed_by: string;
  created_at: string;
  updated_at: string;
  suspended_at: string | null;
  /** chosen from Add apps, by the link its owner shares, the workspace's own app, or brought by another */
  via: "marketplace" | "link" | "own_workspace" | "requirement";
  /** the apps it builds on, by slug */
  requires: string[];
  /** the version of its configuration installed, or null for none */
  configuration_version: number | null;
};

/** A request waiting for a workspace's owners or admins: a member's for an app, or a newer version's for more. */
export type InstallationRequest = {
  id: string;
  kind: "install" | "upgrade";
  app: InstalledApp;
  version: AppVersionRef;
  scopes: InstallScope[];
  added_scopes: string[];
  tools: ToolSummary[];
  /** its tools, by name, new or changed from what's accepted now */
  added_tools: string[];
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

/**
 * The apps a workspace has, by slug, from its list (GET /workspaces/{id}/available-apps): those installed in it, and
 * the foundation apps every workspace has. What decides whether an app's pages and sidebar group are there.
 */
export function installedSlugs(
  apps: readonly Pick<InstallableApp, "slug" | "installation_id" | "included">[],
): string[] {
  return apps.filter((a) => a.installation_id !== null || a.included).map((a) => a.slug);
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

/** Where a workspace adds apps (its marketplace's first page), and where each app's install screen is. */
export function addAppsBase(workspaceSlug: string, appSlug?: string): string {
  const base = `/${workspaceSlug}/apps`;
  return appSlug === undefined ? base : `${base}/${encodeURIComponent(appSlug)}`;
}

/** What a workspace's list holds, as Add apps shows it: bundles, apps, and those included in every workspace. */
export type AvailableSections<A> = { bundles: A[]; apps: A[]; included: A[] };

/** The list's apps in their sections, each keeping the API's order: one rule ranks everyone's. */
export function availableSections<A extends Pick<InstallableApp, "kind">>(list: readonly A[]): AvailableSections<A> {
  return {
    bundles: list.filter((a) => a.kind === "bundle"),
    apps: list.filter((a) => a.kind === "app"),
    included: list.filter((a) => a.kind === "foundation"),
  };
}

/** What installing an app comes to: the apps it brings, those of them installed already, and those every workspace has. */
export type InstallPlan = { brings: RequiredApp[]; installed: RequiredApp[]; included: RequiredApp[] };

/**
 * What installing an app comes to in a workspace, from the workspace's list: each app it requires is included (a
 * foundation app), installed already, or brought with it. Requirements are always Harbinger's own apps.
 */
export function installPlan(
  app: Pick<InstallableApp, "requires">,
  list: readonly Pick<InstallableApp, "slug" | "by_harbinger" | "installation_id">[],
): InstallPlan {
  const plan: InstallPlan = { brings: [], installed: [], included: [] };
  for (const r of app.requires) {
    if (r.foundation) {
      plan.included.push(r);
    } else if (list.some((a) => a.by_harbinger && a.slug === r.slug && a.installation_id !== null)) {
      plan.installed.push(r);
    } else {
      plan.brings.push(r);
    }
  }
  return plan;
}

/** Names in a sentence: "Pipeline", "Pipeline and Quotes", "Pipeline, Quotes and CRM". */
export function listed(names: readonly string[]): string {
  return names.length <= 1 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}

/** Which of the workspace's installed apps use a foundation app, in a line. */
export function usedByLine(usedBy: readonly string[]): string {
  return usedBy.length === 0 ? "No installed app uses it yet." : `Used by ${listed(usedBy)}.`;
}

/** What one of Harbinger's own apps' progress says on its badge, or null for none. */
export function progressLabel(progress: InstallableApp["progress"]): string | null {
  return progress === "planned" ? "Planned" : progress === "in-development" ? "In development" : null;
}

/** What a workspace has, for its overview: installed apps, and the foundation apps one of them uses. */
export function inUse<A extends Pick<InstallableApp, "installation_id" | "included" | "used_by">>(
  list: readonly A[],
): A[] {
  return list.filter((a) => a.installation_id !== null || (a.included && a.used_by.length > 0));
}
