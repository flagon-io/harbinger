// A workspace's objects, their fields and their records, as the app shows them and builds what it sends. Kept free of
// Next.js so node --test runs it as it is. The API decides what's valid and who may change what
// (services/objects, services/records); the app only offers what it would take, and shows what it refuses.

import { can } from "./workspaces.ts";

/** A type a field can have, from GET /field-types. */
export type FieldType = {
  type: string;
  label: string;
  description: string;
  settings: string[];
  /** The filter operators a field of it takes (docs/engineering/filters.md#operators-by-field-type). */
  operators?: string[];
  sortable: boolean;
  filterable: boolean;
  unique: boolean;
  effective_dated: boolean;
  definable: boolean;
};

/** One of a select's choices. */
export type FieldOption = { key: string; label: string; archived?: boolean };

/** A field's settings, as far as the app reads them. */
export type FieldSettings = { options?: FieldOption[]; currency?: string; [setting: string]: unknown };

/** A field of an object: its definition, who defines it, and whether it's one of the object's own. */
export type ObjectField = {
  key: string;
  label: string;
  type: string;
  description?: string;
  required?: boolean;
  unique?: boolean;
  filterable?: boolean;
  effective_dated?: boolean;
  settings?: FieldSettings;
  position?: number;
  archived?: boolean;
  owner: string;
  built_in: boolean;
};

/** An object: a kind of record, an app's or the workspace's own, with its fields. */
export type ObjectDef = {
  key: string;
  label: string;
  plural_label: string;
  description: string;
  owner: string;
  prefix: string;
  display_field: string;
  custom_fields: boolean;
  numbering?: { format: string; gapless?: boolean };
  archived: boolean;
  revision: number;
  fields: ObjectField[];
};

/** One of an object's records, as the API shows it. */
export type ObjectRecord = {
  id: string;
  object: string;
  number: string | null;
  fields: Record<string, unknown>;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
};

/** The workspace's own objects' namespace: custom.project. */
export const CUSTOM_PREFIX = "custom.";

/**
 * The types a field can be given here, in the order the picker lists them: the everyday ones. The API knows more; a
 * field of another type is still listed and shown, as its value's raw form.
 */
export const OFFERED_TYPES = [
  "text",
  "long_text",
  "number",
  "decimal",
  "money",
  "boolean",
  "date",
  "select",
  "email",
  "phone",
  "url",
] as const;

/** The types a field can be of to name an object's records: its display field. */
export const DISPLAY_TYPES: readonly string[] = ["text", "long_text", "email", "phone", "number", "select", "status"];

/** The types the picker offers: the catalog's, in OFFERED_TYPES' order, that can be defined. */
export function offeredTypes(catalog: readonly FieldType[]): FieldType[] {
  return OFFERED_TYPES.flatMap((type) => catalog.filter((t) => t.type === type && t.definable));
}

/** Whether an object is one the workspace made (custom.*), whose records are kept here. */
export function isCustom(object: Pick<ObjectDef, "key" | "owner">): boolean {
  return object.owner === "workspace" && object.key.startsWith(CUSTOM_PREFIX);
}

/** Whether someone with this workspace role may make objects and change their fields: owners and admins. */
export function managesObjects(workspaceRole: string): boolean {
  return can(workspaceRole, "manageObjects");
}

/**
 * A key made from a label, as the API takes one: lowercase letters, digits and underscores, starting with a letter,
 * at most 40 characters. "Due date" is due_date; nothing usable is "".
 */
export function keyFrom(label: string): string {
  return label
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^[^a-z]+/, "")
    .slice(0, 40)
    .replace(/_+$/, "");
}

/** An object's key made from its label: custom.purchase_order for "Purchase order". */
export function objectKeyFrom(label: string): string {
  const name = keyFrom(label);
  return name === "" ? "" : `${CUSTOM_PREFIX}${name}`;
}

/** The fields a form for a record offers: the ones not archived, in the object's order. */
export function liveFields(object: Pick<ObjectDef, "fields">): ObjectField[] {
  return object.fields.filter((f) => !f.archived);
}

/** Whether a page's address can name an object at all: a namespace and a name, custom.project. */
export function isObjectKey(key: string): boolean {
  return /^[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}$/.test(key);
}

/** The most fields a table of records shows, so it stays readable. */
export const MAX_COLUMNS = 6;

/** The fields a table of records shows: the one that names them first, then the rest in order, up to MAX_COLUMNS. */
export function recordColumns(object: Pick<ObjectDef, "display_field" | "fields">): ObjectField[] {
  const fields = liveFields(object);
  const named = fields.filter((f) => f.key === object.display_field);
  return [...named, ...fields.filter((f) => f.key !== object.display_field)].slice(0, MAX_COLUMNS);
}

/**
 * The fields a record's form has a control for: the ones not archived of a type the app offers. Another type's field
 * is left out, for the API to say if a record needs it.
 */
export function formFields(object: Pick<ObjectDef, "fields">): ObjectField[] {
  return liveFields(object).filter((f) => (OFFERED_TYPES as readonly string[]).includes(f.type));
}

/**
 * The names a record's form shows errors on, for formMessage: each field's control's (fields.name), and money's
 * amount and currency. An error for any other field is the form's own message.
 */
export function formErrorNames(fields: readonly ObjectField[]): string[] {
  return fields.flatMap((f) => {
    const name = inputName(f);
    return f.type === "money" ? [name, `${name}.amount`, `${name}.currency`] : [name];
  });
}

/** A select's choices from a form's lines, one a line: each line's label, keyed from it, without blanks or repeats. */
export function optionsFrom(text: string): FieldOption[] {
  const out: FieldOption[] = [];
  for (const line of text.split(/\r?\n/)) {
    const label = line.trim();
    const key = keyFrom(label);
    if (key !== "" && !out.some((o) => o.key === key)) {
      out.push({ key, label });
    }
  }
  return out;
}

const text = (form: FormData, name: string) => {
  const value = form.get(name);
  return typeof value === "string" ? value.trim() : "";
};

/**
 * A new field's body from the add-field form: its label, key, type and whether it's required, and the settings its
 * type needs (a select's choices, one a line; money's currency).
 */
export function fieldBody(form: FormData): Record<string, unknown> {
  const type = text(form, "type");
  const description = text(form, "description");
  const settings: FieldSettings = {};
  if (type === "select") {
    settings.options = optionsFrom(text(form, "options"));
  }
  if (type === "money") {
    settings.currency = text(form, "currency").toUpperCase();
  }
  return {
    key: text(form, "key"),
    label: text(form, "label"),
    type,
    ...(description ? { description } : {}),
    ...(form.get("required") !== null ? { required: true } : {}),
    ...(form.get("filterable") !== null ? { filterable: true } : {}),
    ...(Object.keys(settings).length > 0 ? { settings } : {}),
  };
}

/**
 * A new object's body from its form: its key, its names, what it's for, the field that names its records (a required
 * text field, named as the form says), and, when given, its records' numbers' format.
 */
export function objectBody(form: FormData): Record<string, unknown> {
  const description = text(form, "description");
  const format = text(form, "numbering");
  const nameLabel = text(form, "name_label") || "Name";
  const nameKey = keyFrom(nameLabel) || "name";
  return {
    key: text(form, "key"),
    label: text(form, "label"),
    plural_label: text(form, "plural_label"),
    ...(description ? { description } : {}),
    display_field: nameKey,
    ...(format ? { numbering: { format, gapless: false } } : {}),
    fields: [{ key: nameKey, label: nameLabel, type: "text", required: true }],
  };
}

/** The form's name for a record's field's control: fields.name, as the API names its errors. */
export function inputName(field: Pick<ObjectField, "key">): string {
  return `fields.${field.key}`;
}

/**
 * A record's fields from its form, in their wire forms: text as strings, a number as a number, a decimal as a decimal
 * string, a yes-or-no as true or false, money as its amount and currency. An empty optional field is left out, for
 * the API to keep it empty. A value that isn't a number is sent as it was typed, for the API to say what's wrong.
 */
export function recordValues(fields: readonly ObjectField[], form: FormData): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const field of fields) {
    const name = inputName(field);
    if (field.type === "boolean") {
      out[field.key] = form.get(name) !== null;
      continue;
    }
    if (field.type === "money") {
      const amount = text(form, `${name}.amount`);
      if (amount !== "") {
        out[field.key] = { amount, currency: text(form, `${name}.currency`) || field.settings?.currency || "" };
      }
      continue;
    }
    const value = text(form, name);
    if (value === "") {
      continue;
    }
    if (field.type === "number") {
      const n = Number(value);
      out[field.key] = Number.isFinite(n) ? n : value;
    } else {
      out[field.key] = value;
    }
  }
  return out;
}

/** A record's value as a table shows it: Yes or No, money's amount and currency, a choice's label, else as it is. */
export function displayValue(field: Pick<ObjectField, "type" | "settings"> | undefined, value: unknown): string {
  if (value === null || value === undefined || value === "") {
    return "";
  }
  if (typeof value === "boolean") {
    return value ? "Yes" : "No";
  }
  if (field?.type === "select" && typeof value === "string") {
    return field.settings?.options?.find((o) => o.key === value)?.label ?? value;
  }
  if (typeof value === "object" && value !== null && "amount" in value && "currency" in value) {
    const { amount, currency } = value as { amount: unknown; currency: unknown };
    return `${String(amount)} ${String(currency)}`;
  }
  if (Array.isArray(value)) {
    return value.map((v) => displayValue(field, v)).join(", ");
  }
  if (typeof value === "object") {
    // A record an app's list shows by its name beside its ID (a job's customer), or by its ID alone.
    const { id, name } = value as { id?: unknown; name?: unknown };
    if (typeof name === "string" && name !== "") {
      return name;
    }
    return typeof id === "string" ? id : JSON.stringify(value);
  }
  return String(value);
}

/** A record's name: its display field's value, else its number, else its ID. */
export function recordName(object: Pick<ObjectDef, "display_field" | "fields">, record: ObjectRecord): string {
  const field = object.fields.find((f) => f.key === object.display_field);
  return displayValue(field, record.fields[object.display_field]) || record.number || record.id;
}

/** A type's name as people read it, from the catalog, or the type as the API wrote it. */
export function typeLabel(catalog: readonly FieldType[], type: string): string {
  return catalog.find((t) => t.type === type)?.label ?? type;
}

/** How many fields an object has, in words: "1 field", "4 fields". */
export function fieldCount(n: number): string {
  return n === 1 ? "1 field" : `${n.toLocaleString("en-US")} fields`;
}
