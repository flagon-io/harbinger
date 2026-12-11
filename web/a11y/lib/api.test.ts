import assert from "node:assert/strict";
import { test } from "node:test";

import { apiSteps, closedPort, filesCredentials, memberWorkspaceId, stepEnv } from "./api.ts";

const proxies = ["HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"];

test("Go's toolchain runs online, so it can fetch a module its cache lacks", () => {
  const go = apiSteps("harbinger_a11y_1", "bin/harbinger-a11y").filter((s) => s.command === "go");
  assert.deepEqual(
    go.map((s) => s.args[0]),
    ["run", "build"],
  );
  const env = { PATH: "/bin", HTTPS_PROXY: "http://proxy.example.test:3128" };
  for (const step of go) {
    assert.equal(step.offline, false);
    assert.deepEqual(stepEnv(env, step.offline), env);
  }
});

test("the API runs offline at every step, through to serving", () => {
  const steps = apiSteps("harbinger_a11y_1", "bin/harbinger-a11y").filter((s) => s.command !== "go");
  assert.deepEqual(
    steps.map((s) => s.args.join(" ")),
    [
      "migrate",
      "seed --reset",
      `complimentary ${memberWorkspaceId} unlimited --reason The accessibility checks' member workspace`,
      "serve",
    ],
  );
  for (const step of steps) {
    const env = stepEnv({ PATH: "/bin", https_proxy: "http://proxy.example.test:3128" }, step.offline);
    for (const name of proxies) assert.equal(env[name], closedPort, `${step.args[0]}: ${name}`);
    assert.equal(env.PATH, "/bin");
  }
});

test("the API is served last, once its database is made, migrated and seeded", () => {
  const steps = apiSteps("harbinger_a11y_1", "bin/harbinger-a11y");
  assert.deepEqual(steps.at(-1)?.args, ["serve"]);
  assert.deepEqual(steps[0]?.args, ["run", "./internal/databasetest/freshdb", "harbinger_a11y_1"]);
});

test("the seed runs without Files' credentials, so it skips the photos; serving keeps them", () => {
  const steps = apiSteps("harbinger_a11y_1", "bin/harbinger-a11y");
  const env = { PATH: "/bin", FILES_AWS_ACCESS_KEY_ID: "id", FILES_AWS_SECRET_ACCESS_KEY: "secret" };
  for (const step of steps) {
    const got = stepEnv(env, step.offline, step.without);
    const seeding = step.args[0] === "seed";
    for (const name of filesCredentials) assert.equal(name in got, !seeding, `${step.args[0]}: ${name}`);
  }
  assert.equal(env.FILES_AWS_ACCESS_KEY_ID, "id");
});
