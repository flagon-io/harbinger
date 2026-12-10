import assert from "node:assert/strict";
import { test } from "node:test";

import { clientSource, clientIpHeader, internalTokenHeader } from "@harbinger/config/origin";

import { forwardedClient } from "./client-ip.ts";

const token = "internal-token-0123456789abcdefghijkl";
const behind = clientSource({ APP_ENV: "production", CLIENT_IP_HEADER: "X-Real-IP", TRUSTED_PROXIES: "10.0.0.0/8" });
const none = clientSource({ APP_ENV: "production", CLIENT_IP_HEADER: "none" });

test("the person's address, as the proxy in front names it, goes to the API with the internal token", () => {
  assert.deepEqual(forwardedClient(new Headers({ "X-Real-IP": "203.0.113.7" }), behind, token), {
    [internalTokenHeader]: token,
    [clientIpHeader]: "203.0.113.7",
  });
});

test("naming nobody, or with no header configured, only the token goes: never an address the person sent", () => {
  const sent = new Headers({ [clientIpHeader]: "198.51.100.9", "X-Forwarded-For": "198.51.100.9" });
  assert.deepEqual(forwardedClient(sent, behind, token), { [internalTokenHeader]: token });
  assert.deepEqual(forwardedClient(new Headers({ "X-Real-IP": "198.51.100.9" }), none, token), {
    [internalTokenHeader]: token,
  });
});
