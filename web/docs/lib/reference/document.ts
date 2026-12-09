import { readFile } from "node:fs/promises";

import { internalToken, internalTokenHeader } from "@harbinger/config/origin";

// The API's OpenAPI document, which the reference is rendered from. It's generated from the API's code as the API
// starts and never committed, so it's read from the running API (API_ORIGIN/openapi.json), with the internal token so
// the API's origin lock lets it through, or from a file (OPENAPI_FILE) where the API isn't running. Only APP_ENV=local falls back to a
// local API; elsewhere instrumentation-node.ts stops the server when API_ORIGIN is missing.
function apiOrigin(): string {
  const origin = process.env.API_ORIGIN ?? (process.env.APP_ENV === "local" ? "http://localhost:8080" : undefined);
  if (!origin) throw new Error("API_ORIGIN is not set");
  return origin;
}

// The slice of OpenAPI 3.1 our API produces (Huma generates it), typed as far as the reference reads it.
export interface Schema {
  $ref?: string;
  type?: string | string[];
  format?: string;
  description?: string;
  enum?: unknown[];
  examples?: unknown[];
  default?: unknown;
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  additionalProperties?: boolean | Schema;
  minLength?: number;
  maxLength?: number;
  minimum?: number;
  maximum?: number;
  pattern?: string;
  patternDescription?: string;
}

export interface Parameter {
  name: string;
  in: "path" | "query" | "header" | "cookie";
  description?: string;
  required?: boolean;
  schema?: Schema;
  example?: unknown;
  examples?: Record<string, { value?: unknown }>;
}

export interface MediaType {
  schema?: Schema;
  example?: unknown;
}

export interface Response {
  description?: string;
  content?: Record<string, MediaType>;
}

export interface OperationObject {
  operationId: string;
  summary?: string;
  description?: string;
  tags?: string[];
  parameters?: Parameter[];
  requestBody?: { required?: boolean; content?: Record<string, MediaType> };
  responses?: Record<string, Response>;
  /** who may call it: absent means the document's default; an empty list, anyone */
  security?: Record<string, string[]>[];
}

export interface SecurityScheme {
  type: string;
  scheme?: string;
  bearerFormat?: string;
  description?: string;
}

export interface Document {
  openapi: string;
  info: { title: string; version: string; description?: string };
  tags?: { name: string; description?: string }[];
  paths: Record<string, Record<string, OperationObject>>;
  components?: { schemas?: Record<string, Schema>; securitySchemes?: Record<string, SecurityScheme> };
  security?: Record<string, string[]>[];
}

let cached: Promise<Document> | undefined;

// The document, read once per server; a failed read is tried again on the next request.
export function getDocument(): Promise<Document> {
  cached ??= load().catch((err: unknown) => {
    cached = undefined;
    throw err;
  });
  return cached;
}

async function load(): Promise<Document> {
  const file = process.env.OPENAPI_FILE;
  if (file) return JSON.parse(await readFile(file, "utf8")) as Document;
  // The API may still be starting (`make dev` starts everything at once), so a local read retries for a while.
  const url = `${apiOrigin()}/openapi.json`;
  const attempts = process.env.APP_ENV === "local" ? 30 : 3;
  for (let i = 1; ; i++) {
    try {
      const res = await fetch(url, {
        headers: { Accept: "application/json", [internalTokenHeader]: internalToken(process.env) },
        cache: "no-store",
      });
      if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
      return (await res.json()) as Document;
    } catch (err) {
      if (i >= attempts) throw new Error(`could not read the API's OpenAPI document: ${String(err)}`);
      await new Promise((r) => setTimeout(r, 1000));
    }
  }
}
