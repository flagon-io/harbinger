import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type FilterState,
  type Rule,
  describe,
  filterableFields,
  formatSort,
  fromFilter,
  isComplete,
  newRule,
  operatorLabel,
  operatorsFor,
  parseSort,
  ruleCount,
  sortableFields,
  toFilter,
  valueKind,
  withOperator,
} from "./filters.ts";
import type { FieldType, ObjectField } from "./objects.ts";

// The catalog as GET /field-types serves it, its operators as internal/fields declares them.
const type = (t: string, operators: string[], sortable = true): FieldType => ({
  type: t,
  label: t,
  description: "",
  settings: [],
  operators,
  sortable,
  filterable: true,
  unique: false,
  effective_dated: false,
  definable: true,
});
const equality = ["eq", "neq", "in", "not_in", "is_empty", "is_not_empty"];
const comparisons = ["eq", "neq", "in", "not_in", "lt", "lte", "gt", "gte", "between", "is_empty", "is_not_empty"];
const catalog: FieldType[] = [
  type("text", ["contains", "starts_with", ...equality]),
  type("long_text", ["contains", "is_empty", "is_not_empty"], false),
  type("number", comparisons),
  type("date", ["in_last", "in_next", ...comparisons]),
  type("datetime", ["in_last", "in_next", ...comparisons]),
  type("money", ["currency_in", ...comparisons]),
  type("boolean", ["eq", "is_empty", "is_not_empty"]),
  type("select", equality),
  type("status", ["category_in", ...equality]),
  type("multi_select", ["has_any", "has_all", "has_none", "is_empty", "is_not_empty"], false),
  type("member", ["is_me", ...equality]),
  type("team", ["is_mine", ...equality]),
  type("reference", equality),
  type("geo_point", ["within_distance", "within_area", "is_empty", "is_not_empty"]),
];

const field = (key: string, t: string, more: Partial<ObjectField> = {}): ObjectField => ({
  key,
  label: key[0].toUpperCase() + key.slice(1),
  type: t,
  owner: "workspace",
  built_in: false,
  filterable: true,
  ...more,
});

const stage = field("stage", "select", {
  settings: {
    options: [
      { key: "qualified", label: "Qualified" },
      { key: "proposal", label: "Proposal" },
    ],
  },
});
const types: Record<string, string> = {
  stage: "select",
  owner: "member",
  amount: "money",
  due: "date",
  name: "text",
  tags: "multi_select",
};
const typeOf = (k: string) => types[k];

test("a type's operators are the catalog's, everyday ones first, without those the builder has no input for", () => {
  assert.deepEqual(operatorsFor(field("owner", "member"), catalog), [
    "is_me",
    "eq",
    "neq",
    "in",
    "not_in",
    "is_empty",
    "is_not_empty",
  ]);
  assert.deepEqual(operatorsFor(field("due", "date"), catalog), [
    "eq",
    "neq",
    "lt",
    "lte",
    "gt",
    "gte",
    "between",
    "in_last",
    "in_next",
    "is_empty",
    "is_not_empty",
  ]);
  assert.deepEqual(operatorsFor(field("place", "geo_point"), catalog), ["is_empty", "is_not_empty"]);
  assert.deepEqual(operatorsFor(field("x", "unknown"), catalog), []);
  assert.deepEqual(operatorsFor(field("status", "status"), catalog).slice(0, 1), ["eq"]);
  assert.ok(operatorsFor(field("status", "status"), catalog).includes("category_in"));
  assert.ok(operatorsFor(field("team", "team"), catalog).includes("is_mine"));
});

test("each operator's value has the input its type needs", () => {
  assert.equal(valueKind("text", "contains"), "text");
  assert.equal(valueKind("text", "in"), "texts");
  assert.equal(valueKind("number", "between"), "number_range");
  assert.equal(valueKind("number", "in"), undefined);
  assert.equal(valueKind("date", "in_last"), "relative");
  assert.equal(valueKind("date", "lt"), "date");
  assert.equal(valueKind("select", "in"), "options");
  assert.equal(valueKind("status", "category_in"), "categories");
  assert.equal(valueKind("member", "is_me"), "none");
  assert.equal(valueKind("member", "in"), "members");
  assert.equal(valueKind("reference", "eq"), "reference");
  assert.equal(valueKind("money", "currency_in"), "currencies");
  assert.equal(valueKind("multi_select", "has_all"), "options");
  assert.equal(valueKind("geo_point", "within_distance"), undefined);
  assert.equal(valueKind("boolean", "eq"), "boolean");
});

test("operators read as their type means them", () => {
  assert.equal(operatorLabel("lt", "date"), "is before");
  assert.equal(operatorLabel("lt", "number"), "is less than");
  assert.equal(operatorLabel("ends_with", "email"), "is at domain");
  assert.equal(operatorLabel("is_me", "member"), "is me");
});

test("a filter names only filterable fields not archived, then when records were made and changed", () => {
  const object = {
    fields: [
      field("name", "text"),
      field("notes", "long_text", { filterable: false }),
      field("old", "text", { archived: true }),
    ],
  };
  assert.deepEqual(
    filterableFields(object).map((f) => f.key),
    ["name", "created_at", "updated_at"],
  );
  const sortable = { fields: [field("name", "text"), field("tags", "multi_select")] };
  assert.deepEqual(
    sortableFields(sortable, catalog).map((f) => f.key),
    ["name", "created_at", "updated_at"],
  );
});

test("a new condition starts with its field's first operator, and keeps its value only while the input's the same", () => {
  const r = newRule("r1", stage, catalog);
  assert.deepEqual(r, { kind: "rule", id: "r1", field: "stage", op: "eq", value: undefined });
  const due = newRule("r2", field("due", "date"), catalog);
  const last = withOperator({ ...due, value: "2027-01-04" }, "date", "in_last");
  assert.deepEqual(last.value, { count: 7, unit: "day" });
  assert.equal(withOperator({ ...due, value: "2027-01-04" }, "date", "gt").value, "2027-01-04");
  assert.deepEqual(withOperator(r, "select", "in").value, []);
});

test("only complete conditions are sent", () => {
  const rule = (op: string, value?: unknown): Rule => ({ kind: "rule", id: "x", field: "f", op, value });
  assert.equal(isComplete(rule("eq"), "select"), false);
  assert.equal(isComplete(rule("eq", "qualified"), "select"), true);
  assert.equal(isComplete(rule("in", []), "select"), false);
  assert.equal(isComplete(rule("between", ["1", ""]), "number"), false);
  assert.equal(isComplete(rule("between", ["1", "5"]), "number"), true);
  assert.equal(isComplete(rule("in_last", { count: 0, unit: "day" }), "date"), false);
  assert.equal(isComplete(rule("in_last", { count: 3, unit: "week" }), "date"), true);
  assert.equal(isComplete(rule("lt", { today: 0 }), "date"), true);
  assert.equal(isComplete(rule("is_me"), "member"), true);
  assert.equal(isComplete(rule("gte", { amount: "10", currency: "" }), "money"), false);
});

test("the builder's state becomes the filter language's node", () => {
  const state: FilterState = {
    join: "and",
    items: [
      { kind: "rule", id: "1", field: "stage", op: "in", value: ["qualified", "proposal"] },
      { kind: "rule", id: "2", field: "owner", op: "is_me", value: undefined },
      {
        kind: "group",
        id: "g",
        join: "or",
        rules: [
          { kind: "rule", id: "3", field: "amount", op: "gte", value: { amount: "10000.00", currency: "USD" } },
          { kind: "rule", id: "4", field: "due", op: "in_next", value: { count: 30, unit: "day" } },
        ],
      },
      { kind: "rule", id: "5", field: "name", op: "contains", value: "" },
    ],
  };
  assert.deepEqual(toFilter(state, typeOf), {
    and: [
      { field: "stage", op: "in", value: ["qualified", "proposal"] },
      { field: "owner", op: "is_me" },
      {
        or: [
          { field: "amount", op: "gte", value: { amount: "10000.00", currency: "USD" } },
          { field: "due", op: "in_next", value: { count: 30, unit: "day" } },
        ],
      },
    ],
  });
  assert.equal(ruleCount(state), 5);
});

test("no conditions is every record, a group of one is its condition, and an empty group is dropped", () => {
  assert.deepEqual(toFilter({ join: "and", items: [] }, typeOf), { and: [] });
  assert.deepEqual(toFilter({ join: "or", items: [] }, typeOf), { and: [] });
  assert.deepEqual(
    toFilter(
      {
        join: "or",
        items: [
          {
            kind: "group",
            id: "g",
            join: "and",
            rules: [{ kind: "rule", id: "1", field: "name", op: "eq", value: "a" }],
          },
          { kind: "group", id: "h", join: "and", rules: [] },
        ],
      },
      typeOf,
    ),
    { or: [{ field: "name", op: "eq", value: "a" }] },
  );
  // A field that's no longer the object's can't be sent.
  assert.deepEqual(
    toFilter({ join: "and", items: [{ kind: "rule", id: "1", field: "gone", op: "is_empty" }] }, typeOf),
    {
      and: [],
    },
  );
});

test("a saved filter reads back into the builder, and out again the same", () => {
  let n = 0;
  const id = () => `id${++n}`;
  const node = {
    or: [
      { field: "stage", op: "eq", value: "qualified" },
      {
        and: [
          { field: "tags", op: "has_any", value: ["vip"] },
          { field: "owner", op: "is_me" },
        ],
      },
    ],
  };
  const state = fromFilter(node, id);
  assert.ok(state);
  assert.equal(state.join, "or");
  assert.equal(state.items[1].kind, "group");
  assert.deepEqual(toFilter(state, typeOf), node);
  assert.deepEqual(fromFilter(undefined, id), { join: "and", items: [] });
  assert.deepEqual(toFilter(fromFilter({ field: "name", op: "eq", value: "a" }, id)!, typeOf), {
    and: [{ field: "name", op: "eq", value: "a" }],
  });
});

test("a filter the builder can't show isn't taken apart", () => {
  const id = () => "x";
  assert.equal(fromFilter({ not: { field: "name", op: "contains", value: "a" } }, id), undefined);
  assert.equal(fromFilter({ and: [{ has: { object: "custom.invoice", via: "customer" } }] }, id), undefined);
  assert.equal(fromFilter({ and: [{ or: [{ and: [{ field: "a", op: "is_empty" }] }] }] }, id), undefined);
});

test("a condition reads as a sentence", () => {
  const names = { members: { user_1: "Ada" } };
  const rule = (f: string, op: string, value?: unknown): Rule => ({ kind: "rule", id: "x", field: f, op, value });
  assert.equal(describe(rule("stage", "in", ["qualified", "proposal"]), stage), "Stage is any of Qualified, Proposal");
  assert.equal(describe(rule("owner", "eq", "user_1"), field("owner", "member"), names), "Owner is Ada");
  assert.equal(describe(rule("owner", "is_me"), field("owner", "member")), "Owner is me");
  assert.equal(
    describe(rule("due", "in_last", { count: 1, unit: "week" }), field("due", "date")),
    "Due is in the last 1 week",
  );
  assert.equal(describe(rule("due", "lt", { today: 0 }), field("due", "date")), "Due is before today");
  assert.equal(describe(rule("n", "between", ["1", "5"]), field("n", "number")), "N is between 1 and 5");
  assert.equal(describe(rule("stage", "eq"), stage), "Stage is …");
  assert.equal(describe(rule("gone", "is_empty"), undefined), "gone (no longer a field)");
});

test("a sort round-trips through its text form, at most five fields", () => {
  assert.deepEqual(parseSort("-created_at, name"), [
    { field: "created_at", desc: true },
    { field: "name", desc: false },
  ]);
  assert.deepEqual(parseSort(""), []);
  assert.equal(formatSort(parseSort("-a,b")), "-a,b");
  assert.equal(formatSort("abcdefg".split("").map((f) => ({ field: f, desc: false }))), "a,b,c,d,e");
});
