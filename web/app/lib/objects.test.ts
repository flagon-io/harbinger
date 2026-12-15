import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type FieldType,
  type ObjectField,
  displayValue,
  fieldBody,
  fieldCount,
  formErrorNames,
  formFields,
  isCustom,
  isObjectKey,
  keyFrom,
  liveFields,
  managesObjects,
  objectBody,
  objectKeyFrom,
  offeredTypes,
  optionsFrom,
  recordColumns,
  recordName,
  recordValues,
  typeLabel,
} from "./objects.ts";

const form = (entries: Record<string, string>) => {
  const data = new FormData();
  for (const [name, value] of Object.entries(entries)) {
    data.set(name, value);
  }
  return data;
};

const field = (key: string, type: string, more: Partial<ObjectField> = {}): ObjectField => ({
  key,
  label: key,
  type,
  owner: "workspace",
  built_in: false,
  ...more,
});

const fieldType = (type: string, definable = true): FieldType => ({
  type,
  label: type.toUpperCase(),
  description: "",
  settings: [],
  sortable: true,
  filterable: true,
  unique: false,
  effective_dated: false,
  definable,
});

test("owners and admins make objects and change their fields; members don't", () => {
  assert.equal(managesObjects("owner"), true);
  assert.equal(managesObjects("admin"), true);
  assert.equal(managesObjects("member"), false);
  assert.equal(managesObjects("someday"), false);
});

test("only the workspace's own custom objects keep records here", () => {
  assert.equal(isCustom({ key: "custom.project", owner: "workspace" }), true);
  assert.equal(isCustom({ key: "example.note", owner: "example" }), false);
  assert.equal(isCustom({ key: "custom.project", owner: "example" }), false);
});

test("a key is made from a label as the API takes one", () => {
  assert.equal(keyFrom("Due date"), "due_date");
  assert.equal(keyFrom("  Purchase Order #2 "), "purchase_order_2");
  assert.equal(keyFrom("2nd contact"), "nd_contact");
  assert.equal(keyFrom("Café"), "cafe");
  assert.equal(keyFrom("!!!"), "");
  assert.equal(keyFrom("x".repeat(60)).length, 40);
  assert.equal(objectKeyFrom("Purchase order"), "custom.purchase_order");
  assert.equal(objectKeyFrom(""), "");
});

test("the picker offers the everyday types the API lets a field be defined with, in its own order", () => {
  const catalog = [fieldType("url"), fieldType("text"), fieldType("formula", false), fieldType("money", false)];
  assert.deepEqual(
    offeredTypes(catalog).map((t) => t.type),
    ["text", "url"],
  );
  assert.equal(typeLabel(catalog, "url"), "URL");
  assert.equal(typeLabel(catalog, "rating"), "rating");
});

test("a select's choices are its form's lines, keyed, without blanks or repeats", () => {
  assert.deepEqual(optionsFrom("Open\n\n In progress \r\nopen\nDone"), [
    { key: "open", label: "Open" },
    { key: "in_progress", label: "In progress" },
    { key: "done", label: "Done" },
  ]);
});

// A checked checkbox (Base UI's) sends its name with an empty value; an unchecked one sends nothing.
test("a new field's body carries what its type needs, and nothing that's empty", () => {
  assert.deepEqual(fieldBody(form({ label: "Due", key: "due", type: "date", filterable: "on" })), {
    key: "due",
    label: "Due",
    type: "date",
    filterable: true,
  });
  assert.deepEqual(fieldBody(form({ label: "Notes", key: "notes", type: "long_text", description: "" })), {
    key: "notes",
    label: "Notes",
    type: "long_text",
  });
  assert.deepEqual(
    fieldBody(form({ label: "Stage", key: "stage", type: "select", options: "New\nWon", required: "" })),
    {
      key: "stage",
      label: "Stage",
      type: "select",
      required: true,
      settings: {
        options: [
          { key: "new", label: "New" },
          { key: "won", label: "Won" },
        ],
      },
    },
  );
  assert.deepEqual(fieldBody(form({ label: "Budget", key: "budget", type: "money", currency: "usd" })), {
    key: "budget",
    label: "Budget",
    type: "money",
    settings: { currency: "USD" },
  });
});

test("a new object is named by a required text field, and numbered only when asked", () => {
  assert.deepEqual(
    objectBody(form({ label: "Project", plural_label: "Projects", key: "custom.project", name_label: "" })),
    {
      key: "custom.project",
      label: "Project",
      plural_label: "Projects",
      display_field: "name",
      fields: [{ key: "name", label: "Name", type: "text", required: true }],
    },
  );
  assert.deepEqual(
    objectBody(
      form({
        label: "Ticket",
        plural_label: "Tickets",
        key: "custom.ticket",
        name_label: "Subject",
        description: "Requests",
        numbering: "TKT-{n:4}",
      }),
    ),
    {
      key: "custom.ticket",
      label: "Ticket",
      plural_label: "Tickets",
      description: "Requests",
      display_field: "subject",
      numbering: { format: "TKT-{n:4}", gapless: false },
      fields: [{ key: "subject", label: "Subject", type: "text", required: true }],
    },
  );
});

test("a record's fields go in their wire forms, an empty optional one left out", () => {
  const fields = [
    field("name", "text"),
    field("notes", "long_text"),
    field("seats", "number"),
    field("rate", "decimal"),
    field("budget", "money", { settings: { currency: "USD" } }),
    field("active", "boolean"),
    field("vip", "boolean"),
    field("starts", "date"),
    field("stage", "select"),
    field("bad", "number"),
  ];
  assert.deepEqual(
    recordValues(
      fields,
      form({
        "fields.name": " Acme ",
        "fields.notes": "",
        "fields.seats": "12",
        "fields.rate": "12.50",
        "fields.budget.amount": "1000.00",
        "fields.active": "",
        "fields.starts": "2027-01-04",
        "fields.stage": "won",
        "fields.bad": "twelve",
      }),
    ),
    {
      name: "Acme",
      seats: 12,
      rate: "12.50",
      budget: { amount: "1000.00", currency: "USD" },
      active: true,
      vip: false,
      starts: "2027-01-04",
      stage: "won",
      bad: "twelve",
    },
  );
});

test("a record's value reads as people read it", () => {
  const stage = field("stage", "select", { settings: { options: [{ key: "won", label: "Won" }] } });
  assert.equal(displayValue(field("active", "boolean"), true), "Yes");
  assert.equal(displayValue(field("active", "boolean"), false), "No");
  assert.equal(displayValue(field("budget", "money"), { amount: "12.50", currency: "USD" }), "12.50 USD");
  assert.equal(displayValue(stage, "won"), "Won");
  assert.equal(displayValue(stage, "lost"), "lost");
  assert.equal(displayValue(field("seats", "number"), 12), "12");
  assert.equal(displayValue(field("owner", "reference"), { object: "custom.x", id: "rec_1" }), "rec_1");
  assert.equal(displayValue(field("customer", "reference"), { id: "customer_1", name: "Avery" }), "Avery");
  assert.equal(displayValue(field("tags", "multi_select"), ["a", "b"]), "a, b");
  assert.equal(displayValue(undefined, null), "");
  assert.equal(displayValue(undefined, undefined), "");
});

test("a record is named by its display field, else its number, else its ID", () => {
  const object = { display_field: "name", fields: [field("name", "text")] };
  const record = {
    id: "rec_1",
    object: "custom.project",
    number: "PRJ-0001",
    fields: { name: "Launch" },
    version: 1,
    created_at: "",
    updated_at: "",
    deleted_at: null,
  };
  assert.equal(recordName(object, record), "Launch");
  assert.equal(recordName(object, { ...record, fields: {} }), "PRJ-0001");
  assert.equal(recordName(object, { ...record, fields: {}, number: null }), "rec_1");
});

test("a record's form has controls for the live fields of the types offered, and shows their errors", () => {
  const object = {
    fields: [
      field("name", "text"),
      field("old", "text", { archived: true }),
      field("owner", "reference"),
      field("budget", "money"),
    ],
  };
  const shown = formFields(object);
  assert.deepEqual(
    shown.map((f) => f.key),
    ["name", "budget"],
  );
  assert.deepEqual(formErrorNames(shown), [
    "fields.name",
    "fields.budget",
    "fields.budget.amount",
    "fields.budget.currency",
  ]);
});

test("only a namespace and a name can be an object's key", () => {
  assert.equal(isObjectKey("custom.project"), true);
  assert.equal(isObjectKey("example.note"), true);
  assert.equal(isObjectKey("project"), false);
  assert.equal(isObjectKey("Custom.Project"), false);
  assert.equal(isObjectKey("custom.project/records"), false);
});

test("a table of records shows the field that names them first, and at most six", () => {
  const object = {
    display_field: "name",
    fields: ["a", "b", "name", "c", "d", "e", "f"].map((k) => field(k, "text")),
  };
  assert.deepEqual(
    recordColumns(object).map((f) => f.key),
    ["name", "a", "b", "c", "d", "e"],
  );
});

test("archived fields aren't offered; counts read as words", () => {
  assert.deepEqual(
    liveFields({ fields: [field("a", "text"), field("b", "text", { archived: true })] }).map((f) => f.key),
    ["a"],
  );
  assert.equal(fieldCount(1), "1 field");
  assert.equal(fieldCount(3), "3 fields");
});
