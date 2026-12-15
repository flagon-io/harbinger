import assert from "node:assert/strict";
import { test } from "node:test";

import type { ObjectDef, ObjectField } from "./objects.ts";
import {
  type View,
  type ViewDefinition,
  audienceLabel,
  boardColumns,
  boardFields,
  changed,
  createBody,
  defaultColumns,
  defaultState,
  definitionOf,
  etagOf,
  listPathOf,
  paramsOf,
  pageOf,
  mayChange,
  queryOf,
  sections,
  stateOf,
  valueOf,
  viewChangeMessage,
  viewRecordsPath,
} from "./views.ts";

const field = (key: string, type: string, more: Partial<ObjectField> = {}): ObjectField => ({
  key,
  label: key[0].toUpperCase() + key.slice(1),
  type,
  owner: "workspace",
  built_in: false,
  filterable: true,
  ...more,
});

const object: Pick<ObjectDef, "display_field" | "fields"> = {
  display_field: "name",
  fields: [
    field("stage", "select", {
      settings: {
        options: [
          { key: "open", label: "Open" },
          { key: "won", label: "Won" },
          { key: "old", label: "Old", archived: true },
        ],
      },
    }),
    field("name", "text"),
    field("owner", "member"),
    field("archived_one", "text", { archived: true }),
  ],
};
const typeOf = (k: string) =>
  object.fields.find((f) => f.key === k)?.type ?? (k.endsWith("_at") ? "datetime" : undefined);
let n = 0;
const id = () => `id${++n}`;

const view = (more: Partial<View>): View => ({
  id: "view_1",
  object: "custom.deal",
  name: "Mine",
  owner_kind: "member",
  member_id: "user_me",
  team_id: null,
  created_by: "user_me",
  definition: {},
  version: 3,
  created_at: "2026-12-15T09:30:00Z",
  updated_at: "2026-12-15T09:30:00Z",
  ...more,
});

test("with no view, a list shows the naming field first and every other live one, as a list, in the object's order", () => {
  assert.deepEqual(defaultColumns(object), [{ field: "name" }, { field: "stage" }, { field: "owner" }]);
  const state = defaultState(object);
  assert.deepEqual(definitionOf(state, typeOf), {
    filter: { and: [] },
    sort: "",
    columns: [{ field: "name" }, { field: "stage" }, { field: "owner" }],
    layout: { type: "list" },
  });
});

test("a view's definition round-trips through the list's state", () => {
  const definition: ViewDefinition = {
    filter: { and: [{ field: "owner", op: "is_me" }, { or: [{ field: "stage", op: "eq", value: "open" }] }] },
    sort: "-created_at,name",
    time_zone: "America/Chicago",
    columns: [{ field: "name", width: 240 }, { field: "stage" }],
    layout: { type: "board", field: "stage" },
  };
  const state = stateOf(definition, object, id);
  assert.equal(state.raw, undefined);
  assert.deepEqual(state.sort, [
    { field: "created_at", desc: true },
    { field: "name", desc: false },
  ]);
  // A group of one is saved as its condition.
  assert.deepEqual(definitionOf(state, typeOf), {
    ...definition,
    filter: {
      and: [
        { field: "owner", op: "is_me" },
        { field: "stage", op: "eq", value: "open" },
      ],
    },
  });
  const start = stateOf(definition, object, id);
  assert.equal(changed(state, start, typeOf), false);
  assert.equal(changed({ ...state, sort: [] }, start, typeOf), true);
  assert.equal(changed(defaultState(object), defaultState(object), typeOf), false);
  // A field added to the object since the list opened doesn't make its own state unsaved.
  const grown = { ...object, fields: [...object.fields, field("phase", "select")] };
  const opened = defaultState(object);
  assert.equal(changed(opened, opened, typeOf), false);
  assert.equal(changed(defaultState(grown), opened, typeOf), true);
});

test("a filter the builder can't show is kept as the view has it", () => {
  const definition: ViewDefinition = { filter: { not: { field: "name", op: "contains", value: "x" } } };
  const state = stateOf(definition, object, id);
  assert.deepEqual(state.raw, definition.filter);
  assert.deepEqual(definitionOf(state, typeOf).filter, definition.filter);
  assert.deepEqual(queryOf(state, typeOf), { filter: definition.filter });
});

test("a list's query is its filter, sort and time zone", () => {
  const state = stateOf({ filter: { and: [{ field: "owner", op: "is_me" }] }, sort: "name" }, object, id);
  assert.deepEqual(queryOf(state, typeOf), { filter: { and: [{ field: "owner", op: "is_me" }] }, sort: "name" });
});

test("who may change a view: their own, or a shared one they made or may share", () => {
  const me = { id: "user_me", teams: ["team_a"], shares: false };
  assert.equal(mayChange(view({}), me), true);
  assert.equal(mayChange(view({ member_id: "user_other" }), me), false);
  assert.equal(mayChange(view({ owner_kind: "workspace", member_id: null, created_by: "user_other" }), me), false);
  assert.equal(mayChange(view({ owner_kind: "workspace", member_id: null }), me), true);
  assert.equal(
    mayChange(view({ owner_kind: "team", member_id: null, created_by: "user_other" }), { ...me, shares: true }),
    true,
  );
});

test("the views bar sections them by whose they are, and says who sees each", () => {
  const views = [
    view({ id: "w", owner_kind: "workspace", member_id: null }),
    view({ id: "m" }),
    view({ id: "t", owner_kind: "team", member_id: null, team_id: "team_a" }),
  ];
  assert.deepEqual(
    sections(views).map((s) => [s.label, s.views.map((v) => v.id)]),
    [
      ["Yours", ["m"]],
      ["Your teams'", ["t"]],
      ["Workspace", ["w"]],
    ],
  );
  assert.deepEqual(sections([]), []);
  assert.equal(audienceLabel(views[2], { team_a: "Field" }), "Field");
  assert.equal(audienceLabel(views[0]), "Everyone in the workspace");
  assert.equal(audienceLabel(views[1]), "Only you");
});

test("a view's body, its ETag, and a 412 said as someone else's change", () => {
  assert.deepEqual(createBody("custom.deal", " Open ", { kind: "team", teamId: "team_a" }, { sort: "name" }), {
    object: "custom.deal",
    name: "Open",
    owner_kind: "team",
    team_id: "team_a",
    definition: { sort: "name" },
  });
  assert.deepEqual(createBody("custom.deal", "Mine", { kind: "member", teamId: "team_a" }, {}), {
    object: "custom.deal",
    name: "Mine",
    owner_kind: "member",
    definition: {},
  });
  assert.equal(etagOf(3), '"3"');
  assert.match(viewChangeMessage(412, "Precondition Failed"), /changed elsewhere/);
  assert.equal(viewChangeMessage(422, "Use a field the object has."), "Use a field the object has.");
});

test("a board's columns are the field's live choices in order, then records with none", () => {
  const stage = object.fields[0];
  assert.deepEqual(
    boardFields(object).map((f) => f.key),
    ["stage"],
  );
  const records = [
    { id: "a", fields: { stage: "won" } },
    { id: "b", fields: { stage: "open" } },
    { id: "c", fields: {} },
    { id: "d", fields: { stage: "old" } },
  ];
  const columns = boardColumns(stage, records, (r) => valueOf(r, "stage"));
  assert.deepEqual(
    columns.map((c) => [c.key, c.label, c.records.map((r) => r.id)]),
    [
      ["open", "Open", ["b"]],
      ["won", "Won", ["a"]],
      [null, "No stage", ["c", "d"]],
    ],
  );
  assert.equal(boardColumns(stage, [records[0]], (r) => valueOf(r, "stage")).length, 2);
});

test("a record's value is read wherever its list puts it", () => {
  assert.equal(valueOf({ fields: { a: 1 } }, "a"), 1);
  assert.equal(valueOf({ custom_fields: { a: 2 } }, "a"), 2);
  assert.equal(valueOf({ body: "hi", created_at: "t" }, "created_at"), "t");
});

test("a list's own parameters are the rest of its query string, those given, in order", () => {
  assert.equal(paramsOf({}), "");
  assert.equal(paramsOf({ technician: "", q: undefined }), "");
  assert.equal(paramsOf({ technician: "resource_1", q: "tune up" }), "&q=tune+up&technician=resource_1");
});

test("a list's pages are followed only where the list is", () => {
  const path = listPathOf("ws_1", "custom.deal");
  assert.equal(path, "/workspaces/ws_1/objects/custom.deal/records");
  assert.equal(listPathOf("ws_1", "sales.deal"), undefined);
  assert.equal(listPathOf("ws_1", "customers.customer"), "/workspaces/ws_1/customers");
  assert.equal(listPathOf("ws_1", "fieldservice.job"), "/workspaces/ws_1/jobs");
  assert.equal(listPathOf("ws_1", "toString"), undefined);
  const customers = "https://api.useharbinger.dev/workspaces/ws_1/customers?query_id=q&cursor=c";
  assert.equal(pageOf(customers, "/workspaces/ws_1/customers"), "/workspaces/ws_1/customers?query_id=q&cursor=c");
  assert.equal(pageOf(customers, path!), undefined);
  const next = "https://api.useharbinger.dev/workspaces/ws_1/objects/custom.deal/records?query_id=q&cursor=c";
  assert.equal(pageOf(next, path!), `${path}?query_id=q&cursor=c`);
  assert.equal(pageOf(`${path}?cursor=c`, path!), `${path}?cursor=c`);
  assert.equal(pageOf(path!, path!), undefined);
  assert.equal(pageOf("https://api.useharbinger.dev/workspaces/ws_1/members?cursor=c", path!), undefined);
  assert.equal(pageOf(`${path}/../../members?x=1`, path!), undefined);
  assert.equal(viewRecordsPath("ws_1", "view_1"), "/workspaces/ws_1/views/view_1/records");
});
