// build.sh runs only in the image's build, and only with its keys does it read all of itself, so a mistake there showed
// only on main, where the keys are. These read all of it, here, without building anything.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./build.sh", import.meta.url));

function run(args: string[], env: Record<string, string>) {
  return spawnSync("bash", args, { env: { PATH: process.env.PATH ?? "", ...env }, encoding: "utf8" });
}

test("the whole script parses, the part that runs with a key included", () => {
  const { status, stderr } = run(["-n", script], {});
  assert.equal(status, 0, stderr);
});

test("with a key, a missing setting stops it before it builds, naming the setting", () => {
  const project = run([script, "www"], { POSTHOG_CLI_API_KEY: "test-key" });
  assert.equal(project.status, 1);
  assert.match(project.stderr, /POSTHOG_CLI_PROJECT_ID is not set/);
  assert.doesNotMatch(project.stderr, /test-key/);

  const host = run([script, "www"], { POSTHOG_CLI_API_KEY: "test-key", POSTHOG_CLI_PROJECT_ID: "1" });
  assert.equal(host.status, 1);
  assert.match(host.stderr, /POSTHOG_CLI_HOST is not set/);
});

test("a Server Actions key that isn't base64 of 16, 24 or 32 bytes stops it, without printing the key", () => {
  for (const key of ["plainly-wrong", "c2hvcnQ=", Buffer.alloc(31, 7).toString("base64"), "AAAA AAAA"]) {
    const { status, stderr } = run([script, "app"], { NEXT_SERVER_ACTIONS_ENCRYPTION_KEY: key });
    assert.equal(status, 1, key);
    assert.match(stderr, /NEXT_SERVER_ACTIONS_ENCRYPTION_KEY is not a key/);
    assert.ok(!stderr.includes(key), "the key is never printed");
  }
});

// With a PostHog key and nothing else, a run that passes the key's check stops at the next one, before it builds.
test("a Server Actions key of each AES length passes its check", () => {
  for (const length of [16, 24, 32]) {
    const key = Buffer.alloc(length, 7).toString("base64");
    const { status, stderr } = run([script, "app"], {
      NEXT_SERVER_ACTIONS_ENCRYPTION_KEY: key,
      POSTHOG_CLI_API_KEY: "k",
    });
    assert.equal(status, 1);
    assert.doesNotMatch(stderr, /is not a key/, String(length));
    assert.match(stderr, /POSTHOG_CLI_PROJECT_ID is not set/, "it went on past the key's check");
  }
});
