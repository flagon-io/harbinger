// The filter language as a list's filter builder writes it (docs/engineering/filters.md): the conditions a person
// adds, grouped by "all" or "any", one group deep, turned into the JSON node a list takes by QUERY, and back again
// from a saved view's. Which operators a field offers is its type's, from GET /field-types: the app adds none, and
// offers only those it has an input for. Kept free of Next.js so node --test runs it as it is. The API checks
// everything again: this only builds what it would take.

import type { FieldType, ObjectDef, ObjectField } from "./objects.ts";

/** A condition in the filter language: a field, by key, one of its type's operators, and what the operator takes. */
export type Condition = { field: string; op: string; value?: unknown };

/** A node of the filter language: a group or a condition. has (related records) is the API's; the builder keeps it as it is. */
export type FilterNode =
  { and: FilterNode[] } | { or: FilterNode[] } | { not: FilterNode } | Condition | { has: unknown };

/** How a group's conditions combine: every one, or any one. */
export type Join = "and" | "or";

/** One condition as the builder holds it: its value in the field's own JSON form, undefined until it's given. */
export type Rule = { kind: "rule"; id: string; field: string; op: string; value?: unknown };

/** A group of conditions inside the top one, with its own join: one level, as the builder shows them. */
export type RuleGroup = { kind: "group"; id: string; join: Join; rules: Rule[] };

/** The builder's state: the top group's join and what's in it, conditions or groups of them. */
export type FilterState = { join: Join; items: (Rule | RuleGroup)[] };

/** No filter: every record. */
export const EMPTY_FILTER: FilterState = { join: "and", items: [] };

/** The fields every record has beside its object's own, which a list filters and sorts by (filter.System). */
export const SYSTEM_FIELDS: readonly ObjectField[] = [
  { key: "created_at", label: "Created", type: "datetime", filterable: true, owner: "system", built_in: true },
  { key: "updated_at", label: "Updated", type: "datetime", filterable: true, owner: "system", built_in: true },
];

/** The units in_last and in_next count in. */
export const UNITS = ["day", "week", "month", "quarter", "year"] as const;
export type Unit = (typeof UNITS)[number];

/** A status's stage, as its settings hold it. */
export type Stage = { key: string; label: string; category: string; archived?: boolean };

/** The categories a status's stages are in, in order. */
export const CATEGORIES = ["not_started", "in_progress", "done", "abandoned"] as const;

const CATEGORY_LABEL: Record<string, string> = {
  not_started: "Not started",
  in_progress: "In progress",
  done: "Done",
  abandoned: "Abandoned",
};

/** A status's category as people read it. */
export function categoryLabel(category: string): string {
  return CATEGORY_LABEL[category] ?? category;
}

/**
 * What a condition's value is, for its input: nothing; one or a list of text; a number or two; a date or two; a
 * relative span; one or several options; yes or no; members, teams or records; money; currencies; categories.
 */
export type ValueKind =
  | "none"
  | "text"
  | "texts"
  | "number"
  | "number_range"
  | "date"
  | "date_range"
  | "relative"
  | "option"
  | "options"
  | "boolean"
  | "member"
  | "members"
  | "team"
  | "teams"
  | "reference"
  | "references"
  | "money"
  | "money_range"
  | "currencies"
  | "categories";

const NUMERIC = new Set(["number", "decimal", "percentage", "duration"]);
const DATES = new Set(["date", "datetime"]);
const TEXTUAL = new Set(["text", "email", "phone", "url", "long_text", "rich_text"]);
const CHOICE = new Set(["select", "status"]);

/**
 * The input a condition on a field of `type` with `op` needs, or undefined when the builder has none for it (a
 * place's distance, an area, a recurrence, a quantity's or a rate's units): the API still takes those, and a view
 * holding one keeps it, shown as it is.
 */
export function valueKind(type: string, op: string): ValueKind | undefined {
  if (op === "is_empty" || op === "is_not_empty" || op === "is_me" || op === "is_mine") {
    return "none";
  }
  const many = op === "in" || op === "not_in";
  const range = op === "between";
  const single = ["eq", "neq", "lt", "lte", "gt", "gte"].includes(op);
  const pattern = op === "contains" || op === "starts_with" || op === "ends_with";
  if (pattern) {
    return TEXTUAL.has(type) ? "text" : undefined;
  }
  if (op === "in_last" || op === "in_next") {
    return DATES.has(type) ? "relative" : undefined;
  }
  if (op === "currency_in") {
    return type === "money" ? "currencies" : undefined;
  }
  if (op === "category_in") {
    return type === "status" ? "categories" : undefined;
  }
  if (op === "has_any" || op === "has_all" || op === "has_none") {
    return type === "multi_select" ? "options" : undefined;
  }
  if (!single && !many && !range) {
    return undefined;
  }
  if (TEXTUAL.has(type)) {
    return range ? undefined : many ? "texts" : "text";
  }
  if (NUMERIC.has(type)) {
    return range ? "number_range" : many ? undefined : "number";
  }
  if (DATES.has(type)) {
    return range ? "date_range" : many ? undefined : "date";
  }
  if (type === "money") {
    return range ? "money_range" : many ? undefined : "money";
  }
  if (CHOICE.has(type)) {
    return range ? undefined : many ? "options" : "option";
  }
  if (type === "boolean") {
    return op === "eq" ? "boolean" : undefined;
  }
  if (type === "member" || type === "team" || type === "reference") {
    if (range || !["eq", "neq", "in", "not_in"].includes(op)) {
      return undefined;
    }
    const kind = type === "member" ? "member" : type === "team" ? "team" : "reference";
    return many ? (`${kind}s` as ValueKind) : kind;
  }
  return undefined;
}

/** The order the builder lists a type's operators in: the everyday ones first. */
const OP_ORDER = [
  "is_me",
  "is_mine",
  "eq",
  "neq",
  "in",
  "not_in",
  "contains",
  "starts_with",
  "ends_with",
  "has_any",
  "has_all",
  "has_none",
  "lt",
  "lte",
  "gt",
  "gte",
  "between",
  "in_last",
  "in_next",
  "category_in",
  "currency_in",
  "is_empty",
  "is_not_empty",
];

/**
 * The operators a field offers in the builder: its type's, from the catalog (GET /field-types), that the builder has
 * an input for, in OP_ORDER. A type the catalog doesn't know offers none.
 */
export function operatorsFor(field: Pick<ObjectField, "type">, catalog: readonly FieldType[]): string[] {
  const type = catalog.find((t) => t.type === field.type);
  const ops = (type?.operators ?? []).filter((op) => valueKind(field.type, op) !== undefined);
  return [...ops].sort((a, b) => rank(a) - rank(b));
}

function rank(op: string): number {
  const i = OP_ORDER.indexOf(op);
  return i === -1 ? OP_ORDER.length : i;
}

const OP_LABEL: Record<string, string> = {
  eq: "is",
  neq: "is not",
  in: "is any of",
  not_in: "is none of",
  lt: "is less than",
  lte: "is at most",
  gt: "is more than",
  gte: "is at least",
  between: "is between",
  contains: "contains",
  starts_with: "starts with",
  ends_with: "ends with",
  is_empty: "is empty",
  is_not_empty: "is not empty",
  has_any: "has any of",
  has_all: "has all of",
  has_none: "has none of",
  in_last: "is in the last",
  in_next: "is in the next",
  currency_in: "is in currency",
  is_me: "is me",
  is_mine: "is one of my teams",
  category_in: "is in category",
};

const DATE_OP_LABEL: Record<string, string> = {
  lt: "is before",
  lte: "is on or before",
  gt: "is after",
  gte: "is on or after",
};

/** An operator as people read it, for a field of `type`: "is before" for a date's lt, "is less than" for a number's. */
export function operatorLabel(op: string, type: string): string {
  if (DATES.has(type) && DATE_OP_LABEL[op]) {
    return DATE_OP_LABEL[op];
  }
  if (type === "email" && op === "ends_with") {
    return "is at domain";
  }
  return OP_LABEL[op] ?? op;
}

/**
 * The fields a filter can name: the object's filterable ones not archived (a restricted field the caller can't read
 * isn't in their schema at all), then when each record was made and last changed.
 */
export function filterableFields(object: Pick<ObjectDef, "fields">): ObjectField[] {
  const own = object.fields.filter((f) => f.filterable && !f.archived);
  return [...own, ...SYSTEM_FIELDS.filter((s) => !own.some((f) => f.key === s.key))];
}

/** The fields a list sorts by: those it filters on whose type sorts (the catalog's sortable). */
export function sortableFields(object: Pick<ObjectDef, "fields">, catalog: readonly FieldType[]): ObjectField[] {
  return filterableFields(object).filter(
    (f) => catalog.find((t) => t.type === f.type)?.sortable ?? f.owner === "system",
  );
}

/** A field by key, among the object's and the system's. */
export function fieldOf(object: Pick<ObjectDef, "fields">, key: string): ObjectField | undefined {
  return object.fields.find((f) => f.key === key) ?? SYSTEM_FIELDS.find((f) => f.key === key);
}

/** A value to start a condition with, for its input: a list empty, a relative span 7 days, yes for a boolean. */
export function startingValue(kind: ValueKind | undefined): unknown {
  switch (kind) {
    case "texts":
    case "options":
    case "members":
    case "teams":
    case "references":
    case "currencies":
    case "categories":
      return [];
    case "relative":
      return { count: 7, unit: "day" };
    case "boolean":
      return true;
    default:
      return undefined;
  }
}

/** A new condition on a field: its first operator, and a value to start from. */
export function newRule(id: string, field: ObjectField, catalog: readonly FieldType[]): Rule {
  const op = operatorsFor(field, catalog)[0] ?? "is_not_empty";
  return { kind: "rule", id, field: field.key, op, value: startingValue(valueKind(field.type, op)) };
}

/** A condition with another operator: its value kept while the input stays the same, else started again. */
export function withOperator(rule: Rule, type: string, op: string): Rule {
  const before = valueKind(type, rule.op);
  const after = valueKind(type, op);
  return { ...rule, op, value: before === after ? rule.value : startingValue(after) };
}

const filled = (v: unknown) => v !== undefined && v !== null && !(typeof v === "string" && v.trim() === "");

/** Whether a condition says enough to send: its operator takes nothing, or its value is all there. */
export function isComplete(rule: Rule, type: string): boolean {
  const kind = valueKind(type, rule.op);
  if (kind === undefined) {
    return rule.value !== undefined;
  }
  if (kind === "none") {
    return true;
  }
  const v = rule.value;
  if (Array.isArray(v)) {
    return v.length > 0 && v.every(filled) && (!kind.endsWith("_range") || v.length === 2);
  }
  if (kind === "relative") {
    const r = v as { count?: unknown; unit?: unknown } | undefined;
    return typeof r?.count === "number" && Number.isInteger(r.count) && r.count > 0 && typeof r.unit === "string";
  }
  if (kind === "money") {
    const m = v as { amount?: unknown; currency?: unknown } | undefined;
    return filled(m?.amount) && filled(m?.currency);
  }
  if (kind === "date") {
    return filled(v) && (typeof v === "string" || typeof (v as { today?: unknown }).today === "number");
  }
  return filled(v);
}

/** A condition's node: its field, operator and, when it takes one, its value. */
function conditionOf(rule: Rule): Condition {
  return rule.value === undefined || valueKindIsNone(rule.op)
    ? { field: rule.field, op: rule.op }
    : { field: rule.field, op: rule.op, value: rule.value };
}

const valueKindIsNone = (op: string) => ["is_empty", "is_not_empty", "is_me", "is_mine"].includes(op);

/**
 * The filter a list takes from the builder's state: the top group, and each group inside it, of their complete
 * conditions; a group left with one condition is that condition, and one with none is dropped. No conditions at all
 * is {"and": []}, every record. typeOf names each field's type, so a condition still being written is left out.
 */
export function toFilter(state: FilterState, typeOf: (field: string) => string | undefined): FilterNode {
  const complete = (r: Rule) => {
    const type = typeOf(r.field);
    return type !== undefined && isComplete(r, type);
  };
  const nodes: FilterNode[] = [];
  for (const item of state.items) {
    if (item.kind === "rule") {
      if (complete(item)) {
        nodes.push(conditionOf(item));
      }
      continue;
    }
    const inner = item.rules.filter(complete).map(conditionOf);
    if (inner.length === 1) {
      nodes.push(inner[0]);
    } else if (inner.length > 1) {
      nodes.push(item.join === "and" ? { and: inner } : { or: inner });
    }
  }
  return state.join === "and" ? { and: nodes } : nodes.length === 0 ? { and: [] } : { or: nodes };
}

const isCondition = (n: unknown): n is Condition =>
  typeof n === "object" &&
  n !== null &&
  typeof (n as Condition).field === "string" &&
  typeof (n as Condition).op === "string";

function groupOf(n: unknown): { join: Join; nodes: unknown[] } | undefined {
  if (typeof n !== "object" || n === null) {
    return undefined;
  }
  const keys = Object.keys(n);
  if (keys.length !== 1) {
    return undefined;
  }
  const join = keys[0];
  const nodes = (n as Record<string, unknown>)[join];
  return (join === "and" || join === "or") && Array.isArray(nodes) ? { join, nodes } : undefined;
}

/**
 * The builder's state from a filter, a saved view's: conditions and one level of groups of them. A filter the builder
 * can't show (a not, a related records' condition, groups deeper than one) is undefined: the view keeps it as it
 * is, and the page says the builder can't change it. makeId names each rule and group.
 */
export function fromFilter(node: unknown, makeId: () => string): FilterState | undefined {
  if (node === undefined || node === null) {
    return { join: "and", items: [] };
  }
  const rule = (c: Condition): Rule => ({ kind: "rule", id: makeId(), field: c.field, op: c.op, value: c.value });
  if (isCondition(node)) {
    return { join: "and", items: [rule(node)] };
  }
  const top = groupOf(node);
  if (!top) {
    return undefined;
  }
  const items: (Rule | RuleGroup)[] = [];
  for (const n of top.nodes) {
    if (isCondition(n)) {
      items.push(rule(n));
      continue;
    }
    const inner = groupOf(n);
    if (!inner || !inner.nodes.every(isCondition)) {
      return undefined;
    }
    items.push({ kind: "group", id: makeId(), join: inner.join, rules: (inner.nodes as Condition[]).map(rule) });
  }
  return { join: top.join, items };
}

/** How many conditions a builder's state has, complete or not: what its button counts. */
export function ruleCount(state: FilterState): number {
  return state.items.reduce((n, item) => n + (item.kind === "rule" ? 1 : item.rules.length), 0);
}

/** Names for what a condition's value points at: members', teams' and records' names by ID, for its summary. */
export type Names = {
  members?: Record<string, string>;
  teams?: Record<string, string>;
  records?: Record<string, string>;
};

const RELATIVE_UNIT: Record<string, [string, string]> = {
  day: ["day", "days"],
  week: ["week", "weeks"],
  month: ["month", "months"],
  quarter: ["quarter", "quarters"],
  year: ["year", "years"],
};

/** A relative span as people read it: "7 days", "1 month". */
export function spanLabel(value: unknown): string {
  const { count, unit } = (value ?? {}) as { count?: number; unit?: string };
  const [one, many] = RELATIVE_UNIT[unit ?? ""] ?? [unit ?? "", unit ?? ""];
  return `${count ?? "?"} ${count === 1 ? one : many}`;
}

/** A date's value as people read it: the date, or "today", "3 days from today", "2 days ago". */
export function dateLabel(value: unknown): string {
  if (typeof value === "object" && value !== null && typeof (value as { today?: unknown }).today === "number") {
    const n = (value as { today: number }).today;
    if (n === 0) {
      return "today";
    }
    const days = Math.abs(n) === 1 ? "1 day" : `${Math.abs(n)} days`;
    return n > 0 ? `${days} from today` : `${days} ago`;
  }
  return String(value ?? "");
}

/** One value of a field as a condition's summary shows it: an option's label, a member's name, a record's. */
export function valueLabel(field: ObjectField, value: unknown, names: Names = {}): string {
  if (value === null || value === undefined) {
    return "";
  }
  switch (field.type) {
    case "select":
    case "multi_select":
      return field.settings?.options?.find((o) => o.key === value)?.label ?? String(value);
    case "status":
      return stagesOf(field).find((s) => s.key === value)?.label ?? String(value);
    case "member":
      return names.members?.[String(value)] ?? String(value);
    case "team":
      return names.teams?.[String(value)] ?? String(value);
    case "reference": {
      const id = (value as { id?: string }).id ?? String(value);
      return names.records?.[id] ?? id;
    }
    case "boolean":
      return value === true ? "yes" : "no";
    case "money": {
      const m = value as { amount?: unknown; currency?: unknown };
      return `${String(m.amount ?? "")} ${String(m.currency ?? "")}`.trim();
    }
    case "date":
    case "datetime":
      return dateLabel(value);
    default:
      return String(value);
  }
}

/**
 * A condition in words, for its chip: "Stage is any of Qualified, Proposal", "Due is in the last 7 days", "Owner is
 * me". An incomplete one says what it's waiting for.
 */
export function describe(rule: Rule, field: ObjectField | undefined, names: Names = {}): string {
  if (!field) {
    return `${rule.field} (no longer a field)`;
  }
  const head = `${field.label} ${operatorLabel(rule.op, field.type)}`;
  const kind = valueKind(field.type, rule.op);
  if (kind === "none") {
    return head;
  }
  if (!isComplete(rule, field.type)) {
    return `${head} …`;
  }
  const v = rule.value;
  if (kind === "relative") {
    return `${head} ${spanLabel(v)}`;
  }
  if (kind === "categories") {
    return `${head} ${(v as string[]).map(categoryLabel).join(", ")}`;
  }
  if (Array.isArray(v)) {
    const parts = v.map((x) => (kind === "currencies" ? String(x) : valueLabel(field, x, names)));
    return `${head} ${kind?.endsWith("_range") ? parts.join(" and ") : parts.join(", ")}`;
  }
  return `${head} ${valueLabel(field, v, names)}`;
}

/** A status field's stages, from its settings, in order. */
export function stagesOf(field: Pick<ObjectField, "settings">): Stage[] {
  const stages = field.settings?.stages;
  return Array.isArray(stages) ? (stages as Stage[]) : [];
}

/** A select's or a status's choices: their keys and labels, in order, archived ones left out. */
export function choicesOf(field: Pick<ObjectField, "type" | "settings">): { key: string; label: string }[] {
  if (field.type === "status") {
    return stagesOf(field)
      .filter((s) => !s.archived)
      .map(({ key, label }) => ({ key, label }));
  }
  return (field.settings?.options ?? []).filter((o) => !o.archived).map(({ key, label }) => ({ key, label }));
}

/** One of a sort's fields: its key, and whether it's descending. */
export type SortKey = { field: string; desc: boolean };

/** The most fields a sort names (filter.MaxSorts). */
export const MAX_SORTS = 5;

/** A sort as a list takes it, "-created_at,name", taken apart. */
export function parseSort(sort: string | undefined): SortKey[] {
  return (sort ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter((s) => s !== "" && s !== "-")
    .map((s) => (s.startsWith("-") ? { field: s.slice(1), desc: true } : { field: s, desc: false }));
}

/** A sort as a list takes it: comma-separated keys, - for descending; "" for the object's own order. */
export function formatSort(keys: readonly SortKey[]): string {
  return keys
    .slice(0, MAX_SORTS)
    .map((k) => (k.desc ? `-${k.field}` : k.field))
    .join(",");
}
