import type { Document, OperationObject, Parameter, Schema } from "./document.ts";

// What the reference shows of the API, worked out from its OpenAPI document: its operations, under the tags that
// group them, each with what it takes, what it returns and the errors it names, and examples built from the examples
// every field carries.

export const methods = ["get", "post", "put", "patch", "delete"] as const;
export type Method = (typeof methods)[number];

export interface Field {
  name: string;
  type: string;
  required: boolean;
  description?: string;
  /** its limits and allowed values, in words: "at most 254 characters", "one of owner, admin, member" */
  rules: string[];
  /** an object's fields, or those of each object in a list */
  children: Field[];
}

export interface Returned {
  status: string;
  description: string;
  /** the fields of what it returns, or of each item when it's a list */
  fields: Field[];
  /** whether it's a list of what the fields describe */
  list: boolean;
  /** an example body, when there is one */
  example?: unknown;
}

export interface Operation {
  id: string;
  method: Method;
  path: string;
  summary: string;
  description?: string;
  /** whether it needs someone signed in: a session's token, as a bearer token */
  signedIn: boolean;
  /** its path and query parameters (the session's token is told apart, as signedIn) */
  parameters: Field[];
  body: Field[];
  /** an example request body, when it takes one */
  bodyExample?: Record<string, unknown>;
  /** what it answers when it works */
  success?: Returned;
  /** the errors it names, beyond those any operation can answer */
  errors: { status: string; description: string }[];
  /** an example of each path parameter, to fill the path in a request */
  pathExamples: Record<string, string>;
}

export interface Group {
  /** its page: /api/reference/<slug> */
  slug: string;
  name: string;
  description?: string;
  operations: Operation[];
}

// resolve follows a $ref into components.schemas (the only kind Huma emits).
export function resolve(doc: Document, schema: Schema | undefined): Schema | undefined {
  let s = schema;
  for (let depth = 0; s?.$ref && depth < 20; depth++) {
    s = doc.components?.schemas?.[s.$ref.replace("#/components/schemas/", "")];
  }
  return s;
}

// The document's operations under its tags, in the document's order of tags; any operation without a tag the document
// lists falls under "Other", last.
export function groups(doc: Document): Group[] {
  const byTag = new Map<string, Group>();
  for (const tag of doc.tags ?? []) {
    byTag.set(tag.name, { slug: slugify(tag.name), name: tag.name, description: tag.description, operations: [] });
  }
  for (const [path, item] of Object.entries(doc.paths)) {
    for (const method of methods) {
      const op = item[method];
      if (!op) continue;
      const name = op.tags?.[0] && byTag.has(op.tags[0]) ? op.tags[0] : "Other";
      if (!byTag.has(name)) byTag.set(name, { slug: slugify(name), name, operations: [] });
      byTag.get(name)!.operations.push(operation(doc, method, path, op));
    }
  }
  return [...byTag.values()].filter((g) => g.operations.length > 0);
}

const isAuthorization = (p: Parameter) => p.in === "header" && p.name.toLowerCase() === "authorization";

function operation(doc: Document, method: Method, path: string, op: OperationObject): Operation {
  const bodySchema = resolve(doc, op.requestBody?.content?.["application/json"]?.schema);
  const security = op.security ?? doc.security ?? [];
  const params = (op.parameters ?? []).filter((p) => !isAuthorization(p));
  const responses = Object.entries(op.responses ?? {});
  const ok = responses.find(([status]) => status.startsWith("2"));
  return {
    id: op.operationId,
    method,
    path,
    summary: op.summary ?? op.operationId,
    description: op.description,
    signedIn: security.some((s) => Object.keys(s).length > 0) || (op.parameters ?? []).some(isAuthorization),
    parameters: params.map((p) => parameter(doc, p)),
    body: bodySchema ? fields(doc, bodySchema) : [],
    bodyExample: bodySchema ? (example(doc, bodySchema) as Record<string, unknown>) : undefined,
    success: ok ? returned(doc, ok[0], ok[1]) : undefined,
    errors: responses
      .filter(([status]) => /^[45]/.test(status))
      .map(([status, res]) => ({ status, description: res.description ?? "" })),
    pathExamples: Object.fromEntries(
      params.filter((p) => p.in === "path").map((p) => [p.name, String(parameterExample(doc, p) ?? p.name)]),
    ),
  };
}

function returned(doc: Document, status: string, res: NonNullable<OperationObject["responses"]>[string]): Returned {
  const media = res.content ? Object.values(res.content)[0] : undefined;
  const schema = resolve(doc, media?.schema);
  const list = typeOf(schema) === "array";
  const shape = list ? resolve(doc, schema?.items) : schema;
  return {
    status,
    description: res.description ?? "",
    fields: shape ? fields(doc, shape) : [],
    list,
    example: media?.example ?? (media?.schema ? example(doc, media.schema) : undefined),
  };
}

function parameter(doc: Document, p: Parameter): Field {
  const schema = resolve(doc, p.schema) ?? {};
  return {
    name: p.name,
    type: typeName(doc, schema),
    required: p.required ?? p.in === "path",
    description: p.description ?? schema.description,
    rules: [p.in === "path" ? "in the path" : `in the ${p.in}`, ...rules(schema)],
    children: [],
  };
}

function parameterExample(doc: Document, p: Parameter): unknown {
  if (p.example !== undefined) return p.example;
  const named = Object.values(p.examples ?? {})[0]?.value;
  if (named !== undefined) return named;
  return resolve(doc, p.schema)?.examples?.[0];
}

// An object's properties: the required ones first, in the order the API declares them (the document lists every
// property alphabetically, but its required list keeps the API's order), then the rest.
function properties(schema: Schema): [string, Schema][] {
  const all = schema.properties ?? {};
  const required = (schema.required ?? []).filter((name) => name in all);
  const rest = Object.keys(all).filter((name) => !required.includes(name));
  return [...required, ...rest].map((name) => [name, all[name]]);
}

// An object's fields, required ones first, with the fields of any object (or list of objects) inside, a few levels
// deep.
export function fields(doc: Document, schema: Schema, depth = 0): Field[] {
  const required = new Set(schema.required ?? []);
  return properties(schema).map(([name, raw]) => {
    const s = resolve(doc, raw) ?? {};
    const inner = typeOf(s) === "array" ? resolve(doc, s.items) : s;
    return {
      name,
      type: typeName(doc, s),
      required: required.has(name),
      description: raw.description ?? s.description,
      rules: rules(s),
      children: inner?.properties && depth < 3 ? fields(doc, inner, depth + 1) : [],
    };
  });
}

function typeOf(schema: Schema | undefined): string | undefined {
  if (!schema) return undefined;
  const types = (Array.isArray(schema.type) ? schema.type : [schema.type]).filter(
    (t): t is string => !!t && t !== "null",
  );
  return types[0] ?? (schema.properties || schema.additionalProperties ? "object" : undefined);
}

export function typeName(doc: Document, schema: Schema): string {
  const type = typeOf(schema) ?? "string";
  const nullable = Array.isArray(schema.type) && schema.type.includes("null");
  let name: string;
  if (type === "array") {
    const items = resolve(doc, schema.items);
    name = `array of ${items ? plural(typeName(doc, items)) : "values"}`;
  } else if (type === "string" && schema.format) {
    name = `string (${schema.format})`;
  } else {
    name = type;
  }
  return nullable && type !== "array" ? `${name} or null` : name;
}

function plural(type: string): string {
  return type.startsWith("array") ? type : type.replace(/^(\w+)/, "$1s");
}

function rules(s: Schema): string[] {
  const out: string[] = [];
  if (s.enum) out.push(`one of ${s.enum.map(String).join(", ")}`);
  if (s.minLength !== undefined && s.maxLength !== undefined) {
    out.push(`${s.minLength} to ${s.maxLength} characters`);
  } else if (s.minLength !== undefined) {
    out.push(`at least ${s.minLength} characters`);
  } else if (s.maxLength !== undefined) {
    out.push(`at most ${s.maxLength} characters`);
  }
  if (s.minimum !== undefined) out.push(`at least ${s.minimum}`);
  if (s.maximum !== undefined) out.push(`at most ${s.maximum}`);
  if (s.patternDescription) out.push(s.patternDescription);
  else if (s.pattern) out.push(`matching ${s.pattern}`);
  if (s.default !== undefined) out.push(`${JSON.stringify(s.default)} when left out`);
  return out;
}

// An example of a schema's value: its own example where it has one, otherwise one built from its fields'.
export function example(doc: Document, raw: Schema, depth = 0): unknown {
  const s = resolve(doc, raw);
  if (!s || depth > 8) return null;
  if (s.examples?.length) return s.examples[0];
  if (s.default !== undefined) return s.default;
  if (s.enum?.length) return s.enum[0];
  const type = typeOf(s);
  if (type === "array") return s.items ? [example(doc, s.items, depth + 1)] : [];
  if (type === "object") {
    return Object.fromEntries(properties(s).map(([name, p]) => [name, example(doc, p, depth + 1)]));
  }
  if (type === "integer" || type === "number") return 0;
  if (type === "boolean") return true;
  return "string";
}

// The path with each parameter's example in place: /workspaces/019b… for /workspaces/{workspaceId}.
export function examplePath(op: Operation): string {
  return op.path.replace(/\{([^}]+)\}/g, (whole, name: string) =>
    op.pathExamples[name] !== undefined ? encodeURIComponent(op.pathExamples[name]) : whole,
  );
}

// The widest a sample's line runs where it can be broken: a URL can't be, so one longer than this still scrolls
// sideways in its block, but nothing else does.
export const sampleWidth = 72;

// A JSON body, on one line where it fits in `room`, or spread a key a line, each line after the first indented by
// `indent`.
function json(value: unknown, room: number, indent: string): string {
  const flat = JSON.stringify(value);
  return flat.length <= room ? flat : JSON.stringify(value, null, 2).replace(/\n/g, `\n${indent}`);
}

// A curl command that makes the request, against the given API: an option a line, the URL on a line of its own when
// it won't fit beside the method, and a body spread a key a line when it won't fit on one.
export function curl(op: Operation, api: string): string {
  const command = `curl${op.method === "get" ? "" : ` -X ${op.method.toUpperCase()}`}`;
  const url = `${api}${examplePath(op)}`;
  const lines = `${command} ${url}`.length <= sampleWidth ? [`${command} ${url}`] : [command, url];
  if (op.signedIn) lines.push(`-H "Authorization: Bearer $HARBINGER_TOKEN"`);
  if (op.bodyExample) {
    lines.push(`-H "Content-Type: application/json"`);
    // Inside single quotes, a quote ends the string: it's written '\'' (end, a quoted quote, start again).
    const body = json(op.bodyExample, sampleWidth - "  -d ''".length, "  ").replace(/'/g, "'\\''");
    lines.push(`-d '${body}'`);
  }
  return lines.join(" \\\n  ");
}

// The same request in JavaScript, with fetch, reading what comes back: the headers and the body each spread a line
// apiece when they won't fit on one.
export function javascript(op: Operation, api: string): string {
  const options: string[] = [];
  if (op.method !== "get") options.push(`  method: "${op.method.toUpperCase()}",`);
  const headers: string[] = [];
  if (op.signedIn) headers.push("Authorization: `Bearer ${process.env.HARBINGER_TOKEN}`");
  if (op.bodyExample) headers.push('"Content-Type": "application/json"');
  if (headers.length) {
    const flat = `  headers: { ${headers.join(", ")} },`;
    options.push(
      flat.length <= sampleWidth ? flat : `  headers: {\n${headers.map((h) => `    ${h},`).join("\n")}\n  },`,
    );
  }
  if (op.bodyExample) {
    options.push(
      `  body: JSON.stringify(${json(op.bodyExample, sampleWidth - "  body: JSON.stringify(),".length, "  ")}),`,
    );
  }
  const call = options.length
    ? `const res = await fetch("${api}${examplePath(op)}", {\n${options.join("\n")}\n});`
    : `const res = await fetch("${api}${examplePath(op)}");`;
  const read = op.success?.example !== undefined ? "\nconst body = await res.json();" : "";
  return call + read;
}

export function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}
