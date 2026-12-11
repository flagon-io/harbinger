import { join } from "node:path";

import { defineConfig, devices } from "@playwright/test";

import { closedPort } from "./lib/api.ts";
import { docsProductionOrigin, measuredOrigins, origins, ports, sudoGatedOrigin } from "./lib/servers.ts";

// The accessibility checks, in Chromium, against the apps as they're deployed: production builds (`make build-web`
// first), served by `next start` with their real Content-Security-Policy, and the API beside them, so signed-in pages
// are real ones. Playwright starts them all and stops them when it's done.
//
// They run as APP_ENV=test, said here for each process, never assumed. The API has a database of its own,
// harbinger_a11y_<API port>, on the test database's server (HARBINGER_TEST_DATABASE_URL and
// HARBINGER_TEST_DATABASE_OWNER_URL, or compose.yml's), dropped and made again, empty, as the run starts
// (internal/databasetest/freshdb), then migrated (straight to Postgres) and seeded and served (through the pooler, as
// hosted: compose.yml's PgBouncer). Sharing harbinger_test made runs flaky: `make test` and
// every other run reset the seeded accounts there, signing this run's people out mid-run, and the limits, tokens and
// invitations earlier runs left behind changed what this one met. Mail and the breached-password check are given
// values that go nowhere, and the API runs behind a proxy on a closed port (lib/api.ts), so no request leaves the
// machine: inviting someone (auth.setup.ts) tries to email them, fails, and the API logs it; nothing is sent.
const repo = join(import.meta.dirname, "..", "..");
const ci = Boolean(process.env.CI);
const exe = process.platform === "win32" ? ".exe" : "";
const harbinger = JSON.stringify(join(repo, "bin", `harbinger-a11y${exe}`));

const database = `harbinger_a11y_${ports.api}`;

// The part of the suite to run, for CI's shards: "scan", every page through axe, or "rest", everything else. A shard
// splits the tests by their count, and a page's scan takes ten times a keyboard check's, so each shard takes its share
// of each part apart (.github/workflows/ci.yml). Unset, it's the whole suite. Any project not the scan is in the rest.
const part = process.env.A11Y_PART;
if (part !== undefined && part !== "scan" && part !== "rest") {
  throw new Error(`A11Y_PART is "scan", "rest" or unset`);
}

/** The database URL u, on the run's own database instead. */
function ownDatabase(u: string) {
  const url = new URL(u);
  url.pathname = `/${database}`;
  return url.toString();
}

/** The app role's URL app, on the run's own database, at the owner URL owner's host: Postgres itself. */
function directDatabase(app: string, owner: string) {
  const url = new URL(ownDatabase(app));
  url.host = new URL(owner).host;
  return url.toString();
}

// The internal token the app and the docs call the API with, and the API takes, as each environment has its own.
const internalToken = "a11y-internal-token-0123456789abcdefghij";

const apiEnv = {
  APP_ENV: "test",
  // The API and every service, in one process.
  SERVICES: "all",
  PORT: String(ports.api),
  PUBLIC_URL: origins.api,
  MCP_PUBLIC_URL: `${origins.api}/mcp`,
  APP_PUBLIC_URL: origins.app,
  SITE_PUBLIC_URL: origins.www,
  DOCS_PUBLIC_URL: origins.docs,
  // No operators' console here, and no passkeys: this run's hosts are an address, which no key can be made for.
  SUDO_PUBLIC_URL: "none",
  WEBAUTHN_RP_ID: "none",
  SUDO_GATE: "none",
  DATABASE_URL: ownDatabase(
    process.env.HARBINGER_TEST_DATABASE_URL || "postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger_test",
  ),
  DATABASE_OWNER_URL: ownDatabase(
    process.env.HARBINGER_TEST_DATABASE_OWNER_URL ||
      "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger_test",
  ),
  // The app role straight to Postgres, past the pooler, for LISTEN: the owner's host, as the app role.
  DATABASE_DIRECT_URL: directDatabase(
    process.env.HARBINGER_TEST_DATABASE_URL || "postgres://harbinger_app:harbinger_app@127.0.0.1:6432/harbinger_test",
    process.env.HARBINGER_TEST_DATABASE_OWNER_URL ||
      "postgres://harbinger_owner:harbinger_owner@127.0.0.1:5432/harbinger_test",
  ),
  MAIL_FROM: "Harbinger <hello@harbinger.test>",
  RESEND_API_KEY: "never-reaches-resend",
  BREACH_CHECK_URL: closedPort,
  INTERNAL_TOKEN: internalToken,
  // What secrets are sealed with: a key for this run, holding nothing that's a secret.
  ENCRYPTION_KEY: "a11y:YTExeS1lbmNyeXB0aW9uLWtleS0wMTIzNDU2Nzg5YWI=",
  // Nothing in front: each request's client is its connection, and nothing is locked.
  CLIENT_IP_HEADER: "none",
  ORIGIN_LOCK: "off",
  // Billing on, so the plan choice and the Billing page are scanned: placeholder keys, and the provider's API on the
  // closed port, so nothing reaches it. Nothing here adds a card.
  // Workspace messaging through the log transport: each message is recorded and marked delivered, sending nothing.
  MESSAGING_EMAIL_PROVIDER: "log",
  MESSAGING_SMS_PROVIDER: "log",
  BILLING_PROVIDER: "stripe",
  STRIPE_SECRET_KEY: "sk_test_a11y_never_reaches_stripe",
  STRIPE_WEBHOOK_SECRET: "whsec_a11y_never_used",
  STRIPE_API_URL: closedPort,
  // The assistant on, so its panel and the command palette's Ask AI are scanned: a placeholder key, and the model
  // provider's API on the closed port, so nothing reaches it. Nothing here sends a message to it: the keyboard's
  // check of Ask AI answers in the browser, with a reply of its own.
  AI_PROVIDER: "anthropic",
  ANTHROPIC_API_KEY: "never-reaches-anthropic",
  ANTHROPIC_BASE_URL: closedPort,
  // The test connectors on, as on staging: a built-in calendar and contacts with made-up data, which the connections
  // spec connects through the real UI. No OAuth app is set, so the real connectors say they're not configured.
  CONNECTORS_TEST_PROVIDERS: "on",
  // Routes are planned on straight lines: no routing engine to reach.
  ROUTING_TRAVEL_URL: "none",
  // Addresses are suggested and placed by the fake geocoder: no geocoder to reach.
  GEOCODER_URL: "fake",
  // No GeoIP database: an acceptance keeps its address alone.
  GEOIP_DATABASE: "none",
  // Files on, at a store that isn't there: an upload is signed without reaching it, so a record's files list a file
  // started (auth.setup.ts), waiting for its bytes. Nothing is scanned.
  FILES_AWS_ENDPOINT_URL_S3: closedPort,
  FILES_BUCKET_NAME: "harbinger-files",
  FILES_AWS_REGION: "auto",
  FILES_AWS_ACCESS_KEY_ID: "a11y-never-reaches-storage",
  FILES_AWS_SECRET_ACCESS_KEY: "a11y-never-reaches-storage",
  FILES_SCANNER: "none",
  // No typesetter: no page checked renders a document.
  DOCUMENTS_TYPESETTER: "none",
};

// The install's addresses, which every web app links by: this run's own, so every link leads to what it serves, and its
// policies, www's pages.
const addresses = {
  SITE_PUBLIC_URL: origins.www,
  APP_PUBLIC_URL: origins.app,
  API_PUBLIC_URL: origins.api,
  MCP_PUBLIC_URL: `${origins.api}/mcp`,
  DOCS_PUBLIC_URL: origins.docs,
  TERMS_OF_SERVICE_URL: `${origins.www}/terms`,
  PRIVACY_POLICY_URL: `${origins.www}/privacy`,
  SECURITY_POLICY_URL: `${origins.www}/security`,
};

// Nothing in front of the apps: no header names the client, and nothing is locked.
const webEnv = {
  APP_ENV: "test",
  API_ORIGIN: origins.api,
  NEXT_TELEMETRY_DISABLED: "1",
  CLIENT_IP_HEADER: "none",
  ORIGIN_LOCK: "off",
  INTERNAL_TOKEN: internalToken,
  ...addresses,
  // The optional resources, set, so the app's sidebars and www's footer are checked with every link: links the checks
  // never follow.
  STATUS_PAGE_URL: "https://status.example.com",
  SUPPORT_URL: "mailto:help@example.com",
  // No tiles: the maps draw their places without streets, as an install without any does, and say so.
  MAP_TILES_URL: "none",
};

// Production, with analytics on: a project's key that's no one's, and PostHog on a closed port (production takes only
// an https one), so each app's /ingest passes events on to nowhere and nothing leaves the machine.
const measuredEnv = {
  ...webEnv,
  APP_ENV: "production",
  COMING_SOON: "false",
  POSTHOG_KEY: "phc_a11y_never_reaches_posthog",
  POSTHOG_HOST: "https://127.0.0.1:9",
};

// The operators' console, open (no gate) for its sign-in page, and behind a gate whose one network is reserved for
// documentation (RFC 5737), which refuses this machine, for the page it shows anyone outside.
const sudoEnv = {
  ...webEnv,
  SUDO_PUBLIC_URL: origins.sudo,
  SUDO_GATE: "none",
};
const sudoGatedEnv = {
  ...sudoEnv,
  SUDO_PUBLIC_URL: sudoGatedOrigin,
  SUDO_GATE: "networks",
  SUDO_ALLOWED_NETWORKS: "192.0.2.0/32",
};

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
  // list everywhere, since it prints what the servers write to stderr; github, for CI's annotations, drops it,
  // so a server that died starting said nothing. CI runs the suite in shards (--shard), each keeping a blob report,
  // and merges them in one job, which reports to GitHub and writes the HTML report (.github/workflows/ci.yml).
  reporter: [
    ["list"],
    ...(ci ? [["blob"] as const] : [["html", { open: "never", outputFolder: "playwright-report" }] as const]),
    ["./lib/titles-reporter.ts"],
  ],
  use: {
    ...devices["Desktop Chrome"],
    // CI's runners come with Chrome: using it spares installing Playwright's Chromium and its system libraries.
    ...(ci ? { channel: "chrome" } : {}),
    // No traces: they'd keep the session's cookie.
    trace: "off",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "sign-in", testMatch: /auth\.setup\.ts/ },
    { name: "scan", testMatch: /scan\.spec\.ts/, dependencies: ["sign-in"] },
    { name: "keyboard", testMatch: /keyboard\.spec\.ts/, dependencies: ["sign-in"] },
    { name: "navigation", testMatch: /navigation\.spec\.ts/ },
    { name: "progress", testMatch: /progress\.spec\.ts/, dependencies: ["sign-in"] },
    // Not accessibility, but checked against the same servers: each page's link card (cards.spec.ts).
    { name: "cards", testMatch: /cards\.spec\.ts/, dependencies: ["sign-in"] },
    // Not accessibility either: what analytics store on the device, and Global Privacy Control (privacy.spec.ts).
    { name: "privacy", testMatch: /privacy\.spec\.ts/, dependencies: ["sign-in"] },
    // Nor this: a proxy's rewrite to an app's own page is served in the same request (rewrites.spec.ts).
    { name: "rewrites", testMatch: /rewrites\.spec\.ts/, dependencies: ["sign-in"] },
    // Not accessibility: a calendar connected, tested and disconnected through the real UI (connections.spec.ts).
    { name: "connections", testMatch: /connections\.spec\.ts/, dependencies: ["sign-in"] },
  ].filter((p) => p.name === "sign-in" || !part || (part === "scan") === (p.name === "scan")),
  // Never a server this run didn't start: one already on a port is another run's, perhaps another checkout's, on its
  // own database, and gone when that run ends. Playwright stops at once, saying the port is in use, as freshdb does
  // when another run is connected to this run's database.
  webServer: [
    {
      name: "api",
      // Built and started by lib/api.ts, which keeps Go's toolchain online and the API itself offline.
      command: `node web/a11y/lib/api.ts ${database} ${harbinger}`,
      cwd: repo,
      env: apiEnv,
      url: `${origins.api}/readyz`,
      timeout: 240_000,
      reuseExistingServer: false,
      stdout: "ignore",
      stderr: "pipe",
    },
    ...(["www", "app", "docs"] as const).map((app) => ({
      name: app,
      command: `pnpm exec next start --port ${ports[app]} --hostname 127.0.0.1`,
      cwd: join(repo, "web", app),
      env: webEnv,
      // The app's readiness says it reaches the API too, so the scan never starts against an app that can't.
      url: `${origins[app]}/${app === "app" ? "readyz" : "livez"}`,
      timeout: 60_000,
      reuseExistingServer: false,
      stdout: "ignore" as const,
      stderr: "pipe" as const,
    })),
    // The docs once more, as production runs them, open: what production alone hides (the team's pages and their
    // cards) is checked hidden there (cards.spec.ts). Analytics are on, sending nowhere (measuredEnv), for
    // privacy.spec.ts, as they are on the site's and the app's second runs.
    {
      name: "docs (production)",
      command: `pnpm exec next start --port ${ports.docsProduction} --hostname 127.0.0.1`,
      cwd: join(repo, "web", "docs"),
      env: measuredEnv,
      url: `${docsProductionOrigin}/livez`,
      timeout: 60_000,
      reuseExistingServer: false,
      stdout: "ignore",
      stderr: "pipe",
    },
    ...[
      { name: "sudo", port: ports.sudo, env: sudoEnv, origin: origins.sudo },
      { name: "sudo (gated)", port: ports.sudoGated, env: sudoGatedEnv, origin: sudoGatedOrigin },
    ].map((sudo) => ({
      name: sudo.name,
      command: `pnpm exec next start --port ${sudo.port} --hostname 127.0.0.1`,
      cwd: join(repo, "web", "sudo"),
      env: sudo.env,
      // Its liveness probe, outside the gate: the gated one answers it too.
      url: `${sudo.origin}/livez`,
      timeout: 60_000,
      reuseExistingServer: false,
      stdout: "ignore" as const,
      stderr: "pipe" as const,
    })),
    ...(["www", "app"] as const).map((app) => ({
      name: `${app} (production)`,
      command: `pnpm exec next start --port ${app === "www" ? ports.wwwMeasured : ports.appMeasured} --hostname 127.0.0.1`,
      cwd: join(repo, "web", app),
      env: measuredEnv,
      url: `${measuredOrigins[app]}/livez`,
      timeout: 60_000,
      reuseExistingServer: false,
      stdout: "ignore" as const,
      stderr: "pipe" as const,
    })),
  ],
});
