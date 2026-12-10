import assert from "node:assert/strict";
import { test } from "node:test";

import type { Document } from "./document.ts";
import { curl, example, examplePath, groups, javascript, sampleWidth, typeName } from "./operations.ts";

// A document shaped as the API's is: tags in order, a body by $ref, an array response and an error.
const doc: Document = {
  openapi: "3.1.0",
  info: { title: "Harbinger API", version: "0.1.0" },
  tags: [
    { name: "Meta", description: "The API itself." },
    { name: "Workspaces", description: "Where a business's data lives." },
  ],
  paths: {
    "/workspaces": {
      get: {
        operationId: "list-workspaces",
        summary: "List your workspaces",
        tags: ["Workspaces"],
        responses: {
          "200": {
            description: "OK",
            content: {
              "application/json": {
                schema: { type: "array", items: { $ref: "#/components/schemas/tenants.Workspace" } },
              },
            },
          },
          default: {
            description: "Error",
            content: { "application/json": { schema: { $ref: "#/components/schemas/Error" } } },
          },
        },
      },
      post: {
        operationId: "create-workspace",
        summary: "Create a workspace",
        tags: ["Workspaces"],
        parameters: [{ name: "Authorization", in: "header", description: "Bearer, and the session's token." }],
        requestBody: {
          required: true,
          content: {
            "application/json": { schema: { $ref: "#/components/schemas/tenants.CreateWorkspaceInputBody" } },
          },
        },
        responses: { "201": { description: "Created" } },
      },
    },
    "/": {
      get: { operationId: "get-root", summary: "List the API's routes", tags: ["Meta"] },
    },
    "/workspaces/{workspaceId}": {
      get: {
        operationId: "get-workspace",
        summary: "Get a workspace",
        tags: ["Workspaces"],
        security: [{ session: [] }],
        parameters: [
          {
            name: "workspaceId",
            in: "path",
            required: true,
            schema: { type: "string", examples: ["workspace_01kc54x3swfmn9p7jcbnq7z2mv"] },
          },
        ],
        responses: {
          "200": {
            description: "OK",
            content: { "application/json": { schema: { $ref: "#/components/schemas/tenants.Workspace" } } },
          },
          "404": { description: "Not found" },
        },
      },
    },
    "/untagged": {
      delete: { operationId: "delete-untagged" },
    },
  },
  components: {
    schemas: {
      "tenants.Workspace": {
        type: "object",
        required: ["slug"],
        properties: {
          owner: {
            type: "object",
            required: ["name"],
            properties: { name: { type: "string", examples: ["Ada"] } },
          },
          slug: { type: "string", examples: ["acme"] },
          role: { type: "string", enum: ["owner", "admin", "member"] },
          created_at: { type: "string", format: "date-time", examples: ["2026-12-08T09:30:00Z"] },
        },
      },
      "tenants.CreateWorkspaceInputBody": {
        type: "object",
        required: ["name", "slug"],
        properties: {
          name: { type: "string", maxLength: 100, examples: ["Acme Supply"] },
          slug: { type: "string", minLength: 3, maxLength: 40, examples: ["acme"] },
        },
      },
      Error: {
        type: "object",
        properties: {
          message: { type: "string", examples: ["The given data was invalid."] },
          errors: { type: ["object", "null"], examples: [{ slug: ["The slug is taken."] }] },
        },
      },
    },
  },
};

test("groups follow the document's tags, with untagged operations last", () => {
  assert.deepEqual(
    groups(doc).map((g) => [g.slug, g.operations.map((o) => o.id)]),
    [
      ["meta", ["get-root"]],
      ["workspaces", ["list-workspaces", "create-workspace", "get-workspace"]],
      ["other", ["delete-untagged"]],
    ],
  );
});

test("an operation's body comes from its schema, required fields first", () => {
  const create = groups(doc)[1].operations[1];
  assert.deepEqual(create.body, [
    {
      name: "name",
      type: "string",
      required: true,
      description: undefined,
      rules: ["at most 100 characters"],
      children: [],
    },
    {
      name: "slug",
      type: "string",
      required: true,
      description: undefined,
      rules: ["3 to 40 characters"],
      children: [],
    },
  ]);
  assert.deepEqual(create.bodyExample, { name: "Acme Supply", slug: "acme" });
});

test("it needs someone signed in by its security, or by taking the session's token", () => {
  const [list, create, get] = groups(doc)[1].operations;
  assert.equal(list.signedIn, false);
  assert.equal(create.signedIn, true);
  assert.deepEqual(create.parameters, [], "the token isn't listed as a parameter");
  assert.equal(get.signedIn, true);
});

test("what it returns: a list's item fields, nested objects' fields, and an example", () => {
  const list = groups(doc)[1].operations[0];
  assert.equal(list.success?.status, "200");
  assert.equal(list.success?.list, true);
  assert.deepEqual(
    list.success?.fields.map((f) => [f.name, f.children.map((c) => c.name)]),
    [
      ["slug", []],
      ["owner", ["name"]],
      ["role", []],
      ["created_at", []],
    ],
  );
  assert.deepEqual(list.success?.example, [
    { slug: "acme", owner: { name: "Ada" }, role: "owner", created_at: "2026-12-08T09:30:00Z" },
  ]);
  assert.deepEqual(list.errors, [], "the error any operation can answer isn't one it names");
});

test("the errors it names, and a path filled in from its parameters' examples", () => {
  const get = groups(doc)[1].operations[2];
  assert.deepEqual(get.errors, [{ status: "404", description: "Not found" }]);
  assert.equal(examplePath(get), "/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv");
  assert.deepEqual(get.parameters[0].rules, ["in the path"]);
});

test("types read as words", () => {
  assert.equal(
    typeName(doc, { type: "array", items: { $ref: "#/components/schemas/tenants.Workspace" } }),
    "array of objects",
  );
  assert.equal(typeName(doc, { type: ["string", "null"], format: "email" }), "string (email) or null");
  assert.equal(example(doc, { type: "integer" }), 0);
});

test("curl sends the body, and the token where the operation needs one", () => {
  const [list, create, get] = groups(doc)[1].operations;
  assert.equal(curl(list, "https://api.useharbinger.com"), "curl https://api.useharbinger.com/workspaces");
  assert.equal(
    curl(create, "https://api.useharbinger.com"),
    [
      "curl -X POST https://api.useharbinger.com/workspaces",
      '-H "Authorization: Bearer $HARBINGER_TOKEN"',
      '-H "Content-Type: application/json"',
      `-d '{"name":"Acme Supply","slug":"acme"}'`,
    ].join(" \\\n  "),
  );
  // A URL too long to sit beside the command gets its own line.
  assert.equal(
    curl(get, "https://api.useharbinger.com"),
    [
      "curl",
      "https://api.useharbinger.com/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv",
      '-H "Authorization: Bearer $HARBINGER_TOKEN"',
    ].join(" \\\n  "),
  );
});

// A body too long for one line is spread a key a line, so a sample never runs off its block but for a URL, which
// can't be broken; a quote in it is closed, quoted and reopened, so the shell sends it as written.
test("a long body is spread over lines, in curl and in fetch, and a quote in it survives the shell", () => {
  const [, create] = groups(doc)[1].operations;
  const op = { ...create, bodyExample: { name: "Acme Supply's Northern Warehouse", slug: "acme-northern-warehouse" } };
  const sh = curl(op, "https://api.useharbinger.com");
  assert.ok(
    sh.endsWith(
      `-d '{\n    "name": "Acme Supply'\\''s Northern Warehouse",\n    "slug": "acme-northern-warehouse"\n  }'`,
    ),
  );
  const js = javascript(op, "https://api.useharbinger.com");
  assert.ok(js.includes('  body: JSON.stringify({\n    "name": "Acme Supply\'s Northern Warehouse",\n'), js);
  for (const line of [...sh.split("\n"), ...js.split("\n")]) {
    if (!line.includes("https://")) assert.ok(line.length <= sampleWidth, `${line.length}: ${line}`);
  }
});

test("the same request with fetch", () => {
  const [list, create] = groups(doc)[1].operations;
  assert.equal(
    javascript(list, "https://api.useharbinger.com"),
    'const res = await fetch("https://api.useharbinger.com/workspaces");\nconst body = await res.json();',
  );
  assert.equal(
    javascript(create, "https://api.useharbinger.com"),
    [
      'const res = await fetch("https://api.useharbinger.com/workspaces", {',
      '  method: "POST",',
      "  headers: {",
      "    Authorization: `Bearer ${process.env.HARBINGER_TOKEN}`,",
      '    "Content-Type": "application/json",',
      "  },",
      '  body: JSON.stringify({"name":"Acme Supply","slug":"acme"}),',
      "});",
    ].join("\n"),
  );
});
