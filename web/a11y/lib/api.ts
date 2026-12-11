// The API the checks sign in to, started by Playwright (playwright.config.ts): `node web/a11y/lib/api.ts <database>
// <binary>`, from the repository's root. Its database is made afresh (internal/databasetest/freshdb), then the API is
// built, migrated, seeded and served.
//
// Only the API runs offline, with HTTPS_PROXY and HTTP_PROXY on a closed port, so no request it makes leaves the
// machine. Go's toolchain never does: it downloads any module its cache lacks through the same proxy, and CI's cache
// misses whenever go.sum changes. Run behind the closed port, `go run` couldn't fetch a module, and the API stopped a
// second in, before Playwright had shown a line of its output.
import { spawn, spawnSync } from "node:child_process";

/** A port nothing listens on: a request sent through it fails at once. */
export const closedPort = "http://127.0.0.1:9";

/** One command the API's start runs, whether it runs offline, and any settings it runs without. */
export type Step = { command: string; args: string[]; offline: boolean; without?: string[] };

/**
 * Files' credentials. The API serves with Files on, at a store that isn't there (playwright.config.ts), but the seed
 * would write the demo's photos to it and stop. Seeded without them, Files is off for the seed, which skips the photos.
 */
export const filesCredentials = ["FILES_AWS_ACCESS_KEY_ID", "FILES_AWS_SECRET_ACCESS_KEY"];

/**
 * The seeded workspace the member owns, Northwind Supply (internal/seed): its three members fill Free's cap, and billing
 * is on in this run, so the member couldn't invite the invitee. It's granted unlimited capacity, as an install's
 * operators would (harbinger complimentary).
 */
export const memberWorkspaceId = "workspace_01kc000qqde008000000000081";

/** What starting the API runs, in order: Go's toolchain online, the API itself offline. The last one serves. */
export function apiSteps(database: string, binary: string): Step[] {
  return [
    { command: "go", args: ["run", "./internal/databasetest/freshdb", database], offline: false },
    { command: "go", args: ["build", "-o", binary, "./cmd/harbinger"], offline: false },
    { command: binary, args: ["migrate"], offline: true },
    { command: binary, args: ["seed", "--reset"], offline: true, without: filesCredentials },
    {
      command: binary,
      args: ["complimentary", memberWorkspaceId, "unlimited", "--reason", "The accessibility checks' member workspace"],
      offline: true,
    },
    { command: binary, args: ["serve"], offline: true },
  ];
}

/**
 * The environment a step runs in: env as it is, or, offline, with every proxy on the closed port; either way without
 * the settings named in without.
 */
export function stepEnv(env: NodeJS.ProcessEnv, offline: boolean, without: string[] = []): NodeJS.ProcessEnv {
  const out: NodeJS.ProcessEnv = offline
    ? { ...env, HTTPS_PROXY: closedPort, HTTP_PROXY: closedPort, https_proxy: closedPort, http_proxy: closedPort }
    : { ...env };
  for (const name of without) delete out[name];
  return out;
}

if (import.meta.main) {
  const [database, binary] = process.argv.slice(2);
  if (!database || !binary) {
    console.error("usage: node web/a11y/lib/api.ts <database> <binary>");
    process.exit(2);
  }
  const steps = apiSteps(database, binary);
  const serve = steps.pop()!;
  for (const step of steps) {
    const run = spawnSync(step.command, step.args, {
      stdio: "inherit",
      env: stepEnv(process.env, step.offline, step.without),
    });
    if (run.error) console.error(`${step.command} ${step.args.join(" ")}: ${run.error.message}`);
    if (run.status !== 0) process.exit(run.status || 1);
  }
  const server = spawn(serve.command, serve.args, {
    stdio: "inherit",
    env: stepEnv(process.env, serve.offline, serve.without),
  });
  for (const signal of ["SIGINT", "SIGTERM"] as const) {
    process.on(signal, () => server.kill(signal));
  }
  server.on("error", (err) => {
    console.error(`${serve.command} serve: ${err.message}`);
    process.exit(1);
  });
  server.on("exit", (code, signal) => process.exit(code ?? (signal ? 1 : 0)));
}
