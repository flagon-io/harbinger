// Saved views as the app shows and keeps them (services/search, docs/engineering/filters.md#saved-views): how a person
// comes back to an object's list, its filter, sort, columns and layout, their own, a team's or the workspace's. The
// list's state round-trips through a view's definition, and the board groups what's listed by a choice field. Kept
// free of Next.js so node --test runs it as it is. The API decides who may change which view, and refuses a
// definition that can't run; this only offers what it would take.

import {
  type FilterNode,
  type FilterState,
  type SortKey,
  choicesOf,
  formatSort,
  fromFilter,
  parseSort,
  toFilter,
} from "./filters.ts";
import type { ObjectDef, ObjectField } from "./objects.ts";

/** One of a view's columns: a field, by key, and how wide it's shown (0 for the app's choice). */
export type Column = { field: string; width?: number };

/** How a view lays its records out: a list, or a board by a select or status field. */
export type LayoutType = "list" | "board" | "calendar" | "map" | "timeline";
export type Layout = { type: LayoutType; field?: string; end_field?: string };

/** What a view shows, as the API keeps it. */
export type ViewDefinition = {
  filter?: FilterNode;
  sort?: string;
  time_zone?: string;
  columns?: Column[];
  group_by?: { field: string; by?: string } | null;
  layout?: Layout;
};

/** Whose a view is: a member's own, a team's, or the workspace's. */
export type OwnerKind = "member" | "team" | "workspace";

/** A saved view, as GET /workspaces/{id}/views shows it. */
export type View = {
  id: string;
  object: string;
  name: string;
  owner_kind: OwnerKind;
  member_id: string | null;
  team_id: string | null;
  created_by: string | null;
  definition: ViewDefinition;
  version: number;
  created_at: string;
  updated_at: string;
};

/** The layouts the app draws now: a list, and a board. Calendar, map and timeline come with the objects that need them. */
export const LAYOUTS: readonly LayoutType[] = ["list", "board"];

/**
 * A list's state, what its controls hold: the builder's filter, or, when the builder can't show it, the filter as the
 * view has it (raw); the sort; the columns; and the layout.
 */
export type ListState = {
  filter: FilterState;
  raw?: FilterNode;
  sort: SortKey[];
  timeZone?: string;
  columns: Column[];
  layout: Layout;
};

/** The most columns a list shows unless a view says (objects' MAX_COLUMNS). */
export const DEFAULT_COLUMNS = 6;

/** The columns a list shows when no view says: the field that names records first, then the rest, up to six. */
export function defaultColumns(object: Pick<ObjectDef, "display_field" | "fields">): Column[] {
  const live = object.fields.filter((f) => !f.archived);
  const named = live.filter((f) => f.key === object.display_field);
  return [...named, ...live.filter((f) => f.key !== object.display_field)]
    .slice(0, DEFAULT_COLUMNS)
    .map((f) => ({ field: f.key }));
}

/** A list's state with no view: no filter, the object's order, its default columns, as a list. */
export function defaultState(object: Pick<ObjectDef, "display_field" | "fields">): ListState {
  return { filter: { join: "and", items: [] }, sort: [], columns: defaultColumns(object), layout: { type: "list" } };
}

/** A list's state from a view's definition: what the builder can show of its filter, and the rest as it is. */
export function stateOf(
  definition: ViewDefinition,
  object: Pick<ObjectDef, "display_field" | "fields">,
  makeId: () => string,
): ListState {
  const built = fromFilter(definition.filter, makeId);
  const columns = definition.columns?.length ? definition.columns : defaultColumns(object);
  return {
    filter: built ?? { join: "and", items: [] },
    ...(built ? {} : { raw: definition.filter }),
    sort: parseSort(definition.sort),
    ...(definition.time_zone ? { timeZone: definition.time_zone } : {}),
    columns,
    layout: definition.layout?.type ? definition.layout : { type: "list" },
  };
}

/**
 * A view's definition from a list's state: what saving it keeps. The filter is the builder's, or the view's own when
 * the builder couldn't show it; a board names its field.
 */
export function definitionOf(state: ListState, typeOf: (field: string) => string | undefined): ViewDefinition {
  const layout: Layout =
    state.layout.type === "list" ? { type: "list" } : { type: state.layout.type, field: state.layout.field ?? "" };
  return {
    filter: state.raw ?? toFilter(state.filter, typeOf),
    sort: formatSort(state.sort),
    ...(state.timeZone ? { time_zone: state.timeZone } : {}),
    columns: state.columns.map((c) => (c.width ? { field: c.field, width: c.width } : { field: c.field })),
    layout,
  };
}

/** The body a list's QUERY takes from its state: the filter, the sort and the time zone. */
export function queryOf(
  state: ListState,
  typeOf: (field: string) => string | undefined,
): { filter: FilterNode; sort?: string; time_zone?: string } {
  const d = definitionOf(state, typeOf);
  return {
    filter: d.filter ?? { and: [] },
    ...(d.sort ? { sort: d.sort } : {}),
    ...(d.time_zone ? { time_zone: d.time_zone } : {}),
  };
}

/**
 * Whether a list's state says something other than where it started (the open view's, or the list's own with none):
 * what "Save" would change. The start is kept as it was opened, so a field added to the object since doesn't count.
 */
export function changed(state: ListState, start: ListState, typeOf: (field: string) => string | undefined): boolean {
  return canonical(definitionOf(state, typeOf)) !== canonical(definitionOf(start, typeOf));
}

/** A value as text with its members in order, so two definitions compare by what they say, not how they're written. */
function canonical(v: unknown): string {
  return JSON.stringify(v, (_, x: unknown) =>
    x && typeof x === "object" && !Array.isArray(x)
      ? Object.fromEntries(Object.entries(x as Record<string, unknown>).sort(([a], [b]) => a.localeCompare(b)))
      : x,
  );
}

/** A view's version as its ETag, which If-Match names. */
export function etagOf(version: number): string {
  return `"${version}"`;
}

/** Who's looking: their user ID, the teams they're in, and whether they may share views (views:share). */
export type Viewer = { id: string; teams: readonly string[]; shares: boolean };

/**
 * Whether a viewer may change or delete a view: their own, or a shared one they made or may share views to change
 * (services/search's mayChange). Anything else they may only copy.
 */
export function mayChange(view: Pick<View, "owner_kind" | "member_id" | "created_by">, viewer: Viewer): boolean {
  if (view.owner_kind === "member") {
    return view.member_id === viewer.id;
  }
  return viewer.shares || view.created_by === viewer.id;
}

/** The views bar's sections, in its order: the viewer's own, their teams', the workspace's. */
export type ViewSection = { kind: OwnerKind; label: string; views: View[] };

const SECTION_LABEL: Record<OwnerKind, string> = { member: "Yours", team: "Your teams'", workspace: "Workspace" };

/** The views by whose they are, each section's in the API's order (oldest first); empty sections left out. */
export function sections(views: readonly View[]): ViewSection[] {
  return (["member", "team", "workspace"] as const)
    .map((kind) => ({ kind, label: SECTION_LABEL[kind], views: views.filter((v) => v.owner_kind === kind) }))
    .filter((s) => s.views.length > 0);
}

/** Who sees a view, in words: "Only you", "Field team", "Everyone in the workspace". */
export function audienceLabel(
  view: Pick<View, "owner_kind" | "team_id">,
  teamNames: Record<string, string> = {},
): string {
  if (view.owner_kind === "member") {
    return "Only you";
  }
  if (view.owner_kind === "team") {
    return view.team_id ? (teamNames[view.team_id] ?? "A team") : "A team";
  }
  return "Everyone in the workspace";
}

/** The body that makes a view: its object, name, whose it is and what it shows. */
export function createBody(
  object: string,
  name: string,
  owner: { kind: OwnerKind; teamId?: string },
  definition: ViewDefinition,
): Record<string, unknown> {
  return {
    object,
    name: name.trim(),
    owner_kind: owner.kind,
    ...(owner.kind === "team" && owner.teamId ? { team_id: owner.teamId } : {}),
    definition,
  };
}

/** What a refused change to a view says: a 412 is someone else's change since it was opened. */
export function viewChangeMessage(status: number, message: string): string {
  return status === 412
    ? "This view changed elsewhere since you opened it. Open it again to see that change, or save yours as a new view."
    : message;
}

/** The fields a board can be laid out by: a select or a status, not archived. */
export function boardFields(object: Pick<ObjectDef, "fields">): ObjectField[] {
  return object.fields.filter((f) => !f.archived && (f.type === "select" || f.type === "status"));
}

/** A board's column: a choice's key and label (null for records with none), and its records. */
export type BoardColumn<T> = { key: string | null; label: string; records: T[] };

/**
 * A board's columns: one for each of the field's choices, in order, then "No value" when any record has none, or
 * one no longer offered. valueOf reads a record's value of the field.
 */
export function boardColumns<T>(
  field: Pick<ObjectField, "type" | "settings" | "label">,
  records: readonly T[],
  valueOf: (record: T) => unknown,
): BoardColumn<T>[] {
  const columns: BoardColumn<T>[] = choicesOf(field).map(({ key, label }) => ({ key, label, records: [] }));
  const none: BoardColumn<T> = { key: null, label: `No ${field.label.toLowerCase()}`, records: [] };
  for (const record of records) {
    const v = valueOf(record);
    const column = typeof v === "string" ? columns.find((c) => c.key === v) : undefined;
    (column ?? none).records.push(record);
  }
  return none.records.length > 0 ? [...columns, none] : columns;
}

/**
 * A record's value of a field, whatever shape its list gives: under fields (a custom object's record), under
 * custom_fields (an app's record's own), or beside its ID (built-in fields, created_at and updated_at).
 */
export function valueOf(record: Record<string, unknown>, key: string): unknown {
  for (const bag of ["fields", "custom_fields"]) {
    const values = record[bag];
    if (values && typeof values === "object" && key in values) {
      return (values as Record<string, unknown>)[key];
    }
  }
  return record[key];
}

/**
 * The lists of an app's objects that take the filter language, by object key: each its resource under the workspace.
 * An object joins as its app's list comes onto it.
 */
export const APP_LISTS: Readonly<Record<string, string>> = {
  "customers.customer": "customers",
  "fieldservice.job": "jobs",
};

/**
 * Where an object's list is, in a workspace: a workspace's own object's records, or an app's list that takes the
 * filter language (APP_LISTS). Any other object's has none here yet.
 */
export function listPathOf(workspaceId: string, object: string): string | undefined {
  const ws = `/workspaces/${encodeURIComponent(workspaceId)}`;
  if (object.startsWith("custom.")) {
    return `${ws}/objects/${encodeURIComponent(object)}/records`;
  }
  const resource = Object.hasOwn(APP_LISTS, object) ? APP_LISTS[object] : undefined;
  return resource ? `${ws}/${resource}` : undefined;
}

/** A list's own parameters, beside its filter, by name (a job's technician): each a value, or empty for none. */
export type ListParams = Readonly<Record<string, string | undefined>>;

/** A list's own parameters given a value, in a stable order, as the rest of a query string: "&a=1&b=2", or "". */
export function paramsOf(params: ListParams): string {
  const given = Object.entries(params)
    .filter((e): e is [string, string] => typeof e[1] === "string" && e[1] !== "")
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  return given.length === 0 ? "" : `&${new URLSearchParams(given).toString()}`;
}

/** A list's first page as a QUERY's address asks for it: a page of 25, with its count. */
export const FIRST_PAGE = "?limit=25&count=true";

/**
 * A next page's path and query, from a Link the API sent (an absolute URL, at the API's public address): followed as
 * it is, but only when it's the list's own, so an action can't be pointed anywhere else in the API. undefined
 * otherwise.
 */
export function pageOf(next: string, path: string): string | undefined {
  let url: URL;
  try {
    url = new URL(next, "http://api.invalid");
  } catch {
    return undefined;
  }
  return decodeURIComponent(url.pathname) === decodeURIComponent(path) && url.search !== ""
    ? `${path}${url.search}`
    : undefined;
}

/** The path of a view's records (GET .../views/{viewId}/records): a view run as the person opening it. */
export function viewRecordsPath(workspaceId: string, viewId: string): string {
  return `/workspaces/${encodeURIComponent(workspaceId)}/views/${encodeURIComponent(viewId)}/records`;
}
