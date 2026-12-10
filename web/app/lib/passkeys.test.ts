import assert from "node:assert/strict";
import { test } from "node:test";

import { defaultPasskeyName, passkeyKind } from "./passkeys.ts";

test("a key's kind is said as the list says it", () => {
  assert.equal(passkeyKind("passkey"), "Passkey");
  assert.equal(passkeyKind("security_key"), "Security key");
});

test("a new key's name starts from the device it's made on", () => {
  const agents: [string, string][] = [
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15", "Passkey on iPhone"],
    ["Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X) AppleWebKit/605.1.15", "Passkey on iPad"],
    ["Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36", "Passkey on Android"],
    ["Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15", "Passkey on Mac"],
    ["Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36", "Passkey on Windows"],
    ["Mozilla/5.0 (X11; CrOS x86_64 16000.0.0) AppleWebKit/537.36", "Passkey on Chromebook"],
    ["Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", "Passkey on Linux"],
    ["", "Passkey"],
  ];
  for (const [agent, name] of agents) {
    assert.equal(defaultPasskeyName(agent), name, agent);
  }
});
