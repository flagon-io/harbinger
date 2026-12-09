import assert from "node:assert/strict";
import { test } from "node:test";

import { CLIENT_IP_HEADER, forwardedClient } from "./client-ip.ts";

test("the person's address, as Fly's proxy found it, goes to the API", () => {
  assert.deepEqual(forwardedClient(new Headers({ "Fly-Client-IP": "203.0.113.7" })), {
    [CLIENT_IP_HEADER]: "203.0.113.7",
  });
});

test("without Fly's address, nothing is forwarded: never one the person sent", () => {
  assert.deepEqual(forwardedClient(new Headers({ [CLIENT_IP_HEADER]: "198.51.100.9" })), {});
  assert.deepEqual(forwardedClient(new Headers({ "X-Forwarded-For": "198.51.100.9" })), {});
  assert.deepEqual(forwardedClient(new Headers()), {});
});
