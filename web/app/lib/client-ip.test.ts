import assert from "node:assert/strict";
import { test } from "node:test";

import type { OriginLock } from "@harbinger/config/origin";

import { CLIENT_IP_HEADER, forwardedClient } from "./client-ip.ts";

const secret = "the-edge's-secret-0123456789abcdefghij";
const locked: OriginLock = { mode: "enforce", secret, header: "Harbinger-Origin-Secret" };
const off: OriginLock = { mode: "off", secret: "", header: "" };

test("the person's address, as Fly's proxy found it, goes to the API", () => {
  assert.deepEqual(forwardedClient(new Headers({ "Fly-Client-IP": "203.0.113.7" }), off), {
    [CLIENT_IP_HEADER]: "203.0.113.7",
  });
});

test("through Cloudflare, the address it names goes instead of Cloudflare's own", () => {
  const viaEdge = new Headers({
    "Harbinger-Origin-Secret": secret,
    "CF-Connecting-IP": "203.0.113.7",
    "Fly-Client-IP": "172.70.1.2",
  });
  assert.deepEqual(forwardedClient(viaEdge, locked), { [CLIENT_IP_HEADER]: "203.0.113.7" });
});

test("without Fly's address or Cloudflare's proof, nothing is forwarded: never one the person sent", () => {
  assert.deepEqual(forwardedClient(new Headers({ [CLIENT_IP_HEADER]: "198.51.100.9" }), locked), {});
  assert.deepEqual(forwardedClient(new Headers({ "X-Forwarded-For": "198.51.100.9" }), locked), {});
  assert.deepEqual(forwardedClient(new Headers({ "CF-Connecting-IP": "198.51.100.9" }), locked), {});
  assert.deepEqual(forwardedClient(new Headers(), locked), {});
});
