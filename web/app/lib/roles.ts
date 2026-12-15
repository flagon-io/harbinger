// A workspace's roles and what they, and its teams, grant, as the app shows and edits them. Kept free of Next.js so
// node --test runs it as it is. The API decides who may grant what (services/tenants/roles.go, teamgrants.go): nobody
// grants what they don't hold, and the app only shows what it would refuse.

/** How much of an object's records a grant covers: none, the holder's own, their teams', or all. */
export type Reach = "none" | "own" | "team" | "all";

/** One of the install's permissions, as GET /permissions lists it. */
export type Permission = {
  name: string;
  description: string;
  scope: string;
  /** the object it acts on, or null: it acts on no records, and is granted at all or not at all */
  object: string | null;
  action: string;
  /** the reaches it can be granted at: own, team and all for an object's; all alone otherwise */
  reaches: Exclude<Reach, "none">[];
  admins: Reach;
  members: Reach;
  /** the installed app that declares it, by slug, or null: one of the install's services does */
  app?: string | null;
};

/** A permission a role or a team grants, at its reach. */
export type Grant = { permission: string; reach: Exclude<Reach, "none"> };

/** A role's draft: what publishing it would grant. */
export type RoleDraft = { version: number; grants: Grant[]; created_at: string };

/** One of a workspace's roles: a built-in one (id null, never changing) or one of its own, with its draft. */
export type Role = {
  id: string | null;
  key: string;
  name: string;
  description: string | null;
  built_in: boolean;
  /** the version its members hold; null for a built-in role, and until it's first published */
  published_version: number | null;
  /** what its members hold: a built-in role's, or its published version's */
  grants: Grant[];
  draft: RoleDraft | null;
  member_count: number;
  /** for If-Match: 0 for a built-in role */
  version: number;
  created_at: string | null;
  updated_at: string | null;
};

/** A grant a member holds, and where it's from: their role, or a team (one they're in, or one above it). */
export type AccessGrant = {
  permission: string;
  reach: Exclude<Reach, "none">;
  from: "role" | "team";
  team_id: string | null;
};

/** What a member holds, and from where (GET .../members/{memberId}/access). */
export type MemberAccess = { role: string; grants: AccessGrant[] };

/** Grants by permission, as the editors keep them: a permission not in it isn't granted. */
export type GrantMap = Record<string, Exclude<Reach, "none">>;

const RANK: Record<Reach, number> = { none: 0, own: 1, team: 2, all: 3 };

/** The wider of two reaches. */
export function wider(a: Reach, b: Reach): Reach {
  return RANK[a] >= RANK[b] ? a : b;
}

/** A reach as people read it: for a permission on an object's records, how many; for one that acts on none, whether. */
export function reachLabel(reach: Reach, onRecords: boolean): string {
  if (!onRecords) {
    return reach === "none" ? "Not granted" : "Granted";
  }
  return { none: "No access", own: "Their own", team: "Their teams'", all: "All" }[reach];
}

/** Grants as a map, by permission. */
export function grantMap(grants: readonly Grant[]): GrantMap {
  const out: GrantMap = {};
  for (const g of grants) {
    out[g.permission] = g.reach;
  }
  return out;
}

/** A map's grants as the API takes them: by permission, in its order. */
export function grantList(map: GrantMap): Grant[] {
  return Object.keys(map)
    .sort()
    .map((permission) => ({ permission, reach: map[permission] }));
}

/** A map with one permission set to a reach: none takes it out. */
export function withReach(map: GrantMap, permission: string, reach: Reach): GrantMap {
  const out = { ...map };
  if (reach === "none") {
    delete out[permission];
  } else {
    out[permission] = reach;
  }
  return out;
}

/** What changed from one set of grants to another: each permission newly granted, no longer granted, or at another reach. */
export function grantChanges(
  before: GrantMap,
  after: GrantMap,
): { added: string[]; removed: string[]; changed: string[] } {
  const added: string[] = [];
  const removed: string[] = [];
  const changed: string[] = [];
  for (const name of Object.keys(after).sort()) {
    if (!(name in before)) {
      added.push(name);
    } else if (before[name] !== after[name]) {
      changed.push(name);
    }
  }
  for (const name of Object.keys(before).sort()) {
    if (!(name in after)) {
      removed.push(name);
    }
  }
  return { added, removed, changed };
}

/** Whether two sets of grants are the same. */
export function sameGrants(a: GrantMap, b: GrantMap): boolean {
  const { added, removed, changed } = grantChanges(a, b);
  return added.length + removed.length + changed.length === 0;
}

/** How many changes, in words: "No changes", "1 change", "4 changes". */
export function changeCount(before: GrantMap, after: GrantMap): string {
  const { added, removed, changed } = grantChanges(before, after);
  const n = added.length + removed.length + changed.length;
  if (n === 0) {
    return "No changes";
  }
  return n === 1 ? "1 change" : `${n} changes`;
}

/** What a permission acts on: its object's key, or the resource before its colon (members, webhooks). */
export function resourceOf(name: string): string {
  return name.split(":")[0];
}

/** A key as words: "route_plan" is "Route plan", "access-tokens" is "Access tokens". */
function words(key: string): string {
  const spaced = key.replace(/[-_]+/g, " ").trim();
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

/** A permission's action as people read it: "read" is "Read", "approve-discount" is "Approve discount". */
export function actionLabel(name: string): string {
  return words(name.split(":")[1] ?? name);
}

/** A row of an editor: a permission, what it lets someone do, and the reaches it can have, none first. */
export type PermissionRow = {
  name: string;
  label: string;
  description: string;
  /** whether it acts on an object's records, so its reaches are counted in records */
  onRecords: boolean;
  reaches: Reach[];
  /** whether the catalog no longer lists it: a restricted field's permission, or one its app took away */
  unlisted: boolean;
};

/** A group of an editor's rows: the permissions on one object, or one of the workspace's own resources. */
export type PermissionGroup = {
  key: string;
  title: string;
  /** the app it belongs to ("crm"), or null: the workspace's own */
  app: string | null;
  rows: PermissionRow[];
};

/**
 * The catalog, grouped as an editor shows it: one group per object or resource, the workspace's own first, then each
 * app's, by app and object, each permission in the catalog's order. Granted permissions the catalog doesn't list (a
 * restricted field's, granted by name, or one its app no longer declares) are shown too, in their object's group, so
 * saving never drops them unseen.
 */
export function permissionGroups(catalog: readonly Permission[], granted: readonly string[] = []): PermissionGroup[] {
  const groups = new Map<string, PermissionGroup>();
  const group = (resource: string) => {
    const dot = resource.indexOf(".");
    // A restricted field's permission (crm.deal.cost_price:read) belongs with its object (crm.deal).
    const parts = resource.split(".");
    const key = parts.length > 2 ? parts.slice(0, 2).join(".") : resource;
    let g = groups.get(key);
    if (!g) {
      g = {
        key,
        title: words(dot === -1 ? key : key.slice(key.indexOf(".") + 1)),
        app: dot === -1 ? null : key.slice(0, dot),
        rows: [],
      };
      groups.set(key, g);
    }
    return g;
  };
  const listed = new Set<string>();
  for (const p of catalog) {
    listed.add(p.name);
    group(p.object ?? resourceOf(p.name)).rows.push({
      name: p.name,
      label: actionLabel(p.name),
      description: p.description,
      onRecords: p.object !== null,
      reaches: ["none", ...p.reaches],
      unlisted: false,
    });
  }
  for (const name of [...granted].sort()) {
    if (listed.has(name)) {
      continue;
    }
    listed.add(name);
    const resource = resourceOf(name);
    const field = resource.split(".").length > 2 ? resource.split(".").slice(2).join(".") : null;
    group(resource).rows.push({
      name,
      label: field ? `${actionLabel(name)} ${words(field).toLowerCase()}` : actionLabel(name),
      description: field
        ? `A restricted field's permission, granted by name.`
        : "No longer declared by any app on the install: it grants nothing.",
      onRecords: false,
      reaches: ["none", "all"],
      unlisted: true,
    });
  }
  return [...groups.values()].sort(
    (a, b) =>
      Number(a.app !== null) - Number(b.app !== null) ||
      (a.app ?? "").localeCompare(b.app ?? "") ||
      a.key.localeCompare(b.key),
  );
}

/** How many of a group's permissions a set of grants holds, in words: "2 of 7". */
export function groupCount(group: PermissionGroup, grants: GrantMap): string {
  return `${group.rows.filter((r) => r.name in grants).length} of ${group.rows.length}`;
}

/** Whether a set of grants holds a permission (at any reach). */
export function holds(grants: readonly { permission: string }[] | undefined, permission: string): boolean {
  return grants?.some((g) => g.permission === permission) ?? false;
}

/**
 * The API's refusal of grants, put on the rows it's about: a field error on grants (whose message names the
 * permission, "The grants crm.deal:x: granted twice"), on one of them by its place in what was sent (grants.3.reach), or a
 * 403 naming the permission held too narrowly. What isn't about one row is the form's message.
 */
export function grantErrors(
  failed: { message: string; errors?: Record<string, string> },
  sent: readonly Grant[],
): { rows: Record<string, string>; message?: string } {
  const rows: Record<string, string> = {};
  const rest: string[] = [];
  for (const [field, message] of Object.entries(failed.errors ?? {})) {
    const item = /^grants\.(\d+)(?:\.|$)/.exec(field);
    if (item && sent[Number(item[1])]) {
      rows[sent[Number(item[1])].permission] ??= message;
      continue;
    }
    // The API says it of the field, then the permission: "The grants members:manage: acts on no records, ...".
    const named = field === "grants" ? /^(?:The grants )?(\S+:\S+?): (.+)$/.exec(message) : null;
    if (named) {
      rows[named[1]] ??= named[2].charAt(0).toUpperCase() + named[2].slice(1);
      continue;
    }
    rest.push(message);
  }
  if (Object.keys(failed.errors ?? {}).length === 0) {
    // A 403: "This role grants crm.deal:read wider than you hold it: ...", about the permission it names.
    const name = sent.map((g) => g.permission).find((p) => failed.message.includes(` ${p} `));
    if (name) {
      rows[name] = "Wider than you hold it: nobody grants what they don't hold.";
    }
    return { rows, message: failed.message };
  }
  return { rows, message: rest.length > 0 ? rest.join(" ") : undefined };
}

/** Where one of a member's grants comes from, at its reach. */
export type Source = { from: "role" | "team"; team_id: string | null; reach: Exclude<Reach, "none"> };

/** A permission a member holds: at the widest reach of its grants, and each grant. */
export type Held = { permission: string; reach: Exclude<Reach, "none">; sources: Source[] };

/**
 * A member's access, a permission at a time: the widest reach any of its grants gives, and each grant, their role's
 * first, then each team's. In the order of the API's answer, by permission.
 */
export function explainAccess(access: MemberAccess): Held[] {
  const out = new Map<string, Held>();
  for (const g of access.grants) {
    const held = out.get(g.permission) ?? { permission: g.permission, reach: g.reach, sources: [] };
    held.reach = wider(held.reach, g.reach) as Held["reach"];
    held.sources.push({ from: g.from, team_id: g.team_id, reach: g.reach });
    out.set(g.permission, held);
  }
  for (const held of out.values()) {
    held.sources.sort((a, b) => Number(a.from === "team") - Number(b.from === "team"));
  }
  return [...out.values()];
}

/** A role's key from its name, as the API takes one: lowercase words joined by hyphens, a letter first, 40 at most. */
export function roleKeyFrom(name: string): string {
  const key = name
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^[^a-z]+/, "")
    .slice(0, 40)
    .replace(/-+$/, "");
  return key;
}

/** The keys no workspace's own role may have: the built-in roles', and those kept for built-in roles to come. */
export const RESERVED_ROLE_KEYS: ReadonlySet<string> = new Set([
  "owner",
  "admin",
  "member",
  "billing",
  "guest",
  "custom",
]);

/** Where a role stands, in a word: built in, published (with a draft or not), or a draft never published. */
export function roleState(
  role: Pick<Role, "built_in" | "published_version" | "draft">,
): "built-in" | "published" | "changed" | "draft" {
  if (role.built_in) {
    return "built-in";
  }
  if (role.published_version === null) {
    return "draft";
  }
  return role.draft ? "changed" : "published";
}

/** A role's address in its paths: a built-in role's key, or one of the workspace's own's ID. */
export function rolePathId(role: Pick<Role, "id" | "key">): string {
  return role.id ?? role.key;
}

/** How many permissions something grants, in words: "Grants nothing.", "Grants 1 permission.", "Grants 4 permissions." */
export function grantCount(n: number): string {
  if (n === 0) {
    return "Grants nothing.";
  }
  return n === 1 ? "Grants 1 permission." : `Grants ${n} permissions.`;
}
