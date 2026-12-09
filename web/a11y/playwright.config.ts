import { join } from "node:path";

import { defineConfig, devices } from "@playwright/test";

import { origins, ports } from "./lib/servers.ts";

// The accessibility checks, in Chromium, against the apps as they're deployed: production builds (`make build-web`
// first), served by `next start` with their real Content-Security-Policy, and the API beside them, so signed-in pages
// are real ones. Playwright starts all three and stops them when it's done.
//
// They run as APP_ENV=test, said here for each process, never assumed. The API uses the test database, as `make test`
// does (HARBINGER_TEST_DATABASE_URL and HARBINGER_TEST_DATABASE_OWNER_URL, or compose.yml's harbinger_test), migrated
// and its seeded accounts put back as written before it starts. Mail and the breached-password check are given
// values that go nowhere, and HTTPS_PROXY points at a closed port, so no request leaves the machine: inviting someone
// (auth.setup.ts) tries to email them, fails, and the API logs it; nothing is sent.
const repo = join(import.meta.dirname, "..", "..");
const ci = Boolean(process.env.CI);
const exe = process.platform === "win32" ? ".exe" : "";
const harbinger = JSON.stringify(join(repo, "bin", `harbinger-a11y${exe}`));

const apiEnv = {
  APP_ENV: "test",
  PORT: String(ports.api),
  PUBLIC_URL: origins.api,
  MCP_PUBLIC_URL: `${origins.api}/mcp`,
  DATABASE_URL:
    process.env.HARBINGER_TEST_DATABASE_URL || "postgres://harbinger_app:harbinger_app@127.0.0.1:5432/harbinger_test",
  DATABASE_OWNER_URL:
    process.env.HARBINGER_TEST_DATABASE_OWNER_URL ||
    "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger_test",
  MAIL_FROM: "Harbinger <hello@harbinger.test>",
  RESEND_API_KEY: "never-reaches-resend",
  PWNED_PASSWORDS_URL: "http://127.0.0.1:9",
  HTTPS_PROXY: "http://127.0.0.1:9",
};

const webEnv = { APP_ENV: "test", API_ORIGIN: origins.api, NEXT_TELEMETRY_DISABLED: "1" };

export default defineConfig({
  testDir: "tests",
  fullyParallel: true,
  forbidOnly: ci,
  retries: 0,
  workers: ci ? 4 : "50%",
  timeout: 90_000,
  expect: { timeout: 10_000 },
  // The axe results of every failing page, and the run's report: CI uploads both when the scan fails.
  outputDir: "test-results",
  reporter: [
    [ci ? "github" : "list"],
    ["html", { open: "never", outputFolder: "playwright-report" }],
    ["./lib/titles-reporter.ts"],
  ],
  use: {
    ...devices["Desktop Chrome"],
    // No traces: they'd keep the session's cookie.
    trace: "off",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "sign-in", testMatch: /auth\.setup\.ts/ },
    { name: "scan", testMatch: /scan\.spec\.ts/, dependencies: ["sign-in"] },
    { name: "keyboard", testMatch: /keyboard\.spec\.ts/, dependencies: ["sign-in"] },
    { name: "navigation", testMatch: /navigation\.spec\.ts/ },
  ],
  webServer: [
    {
      name: "api",
      command: `go build -o ${harbinger} ./cmd/harbinger && ${harbinger} migrate && ${harbinger} seed --reset && ${harbinger} serve`,
      cwd: repo,
      env: apiEnv,
      url: `${origins.api}/readyz`,
      timeout: 240_000,
      reuseExistingServer: !ci,
      stdout: "ignore",
      stderr: "pipe",
    },
    ...(["www", "docs"] as const).map((app) => ({
      name: app,
      command: `pnpm exec next start --port ${ports[app]} --hostname 127.0.0.1`,
      cwd: join(repo, "web", app),
      env: webEnv,
      // www's readiness says it reaches the API too, so the scan never starts against a www that can't.
      url: `${origins[app]}/${app === "www" ? "readyz" : "livez"}`,
      timeout: 60_000,
      reuseExistingServer: !ci,
      stdout: "ignore" as const,
      stderr: "pipe" as const,
    })),
  ],
});
