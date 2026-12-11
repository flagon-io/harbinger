#!/usr/bin/env node
// Proves the self-hosting example runs as a stranger would run it: .deploy/compose, from this checkout, with only the
// values its example.env asks for, no public site and no docs. It brings up Postgres, the API, the app and Mailpit
// under a compose project of its own, signs someone up with the code emailed to them, makes a workspace, then reads
// the API's root, the email and the app's pages, signed out and in, and fails on any link or redirect that leads
// anywhere but the install's own addresses, on a page that isn't there answering anything but 404, and on the API
// believing an X-Forwarded-For entry a client wrote. Then it stops everything and removes the volumes.
//
//   node scripts/self-host-check.mjs           # or: make self-host-check
//   node scripts/self-host-check.mjs --keep    # leave it running, to look around
//
// Its ports and network, so it runs beside `make dev` and the example itself: HARBINGER_CHECK_API_PORT (18080),
// HARBINGER_CHECK_APP_PORT (13002), HARBINGER_CHECK_MAILPIT_PORT (18025) and HARBINGER_CHECK_SUBNET (172.31.84, the
// example's HARBINGER_SUBNET), under a compose project of its own, HARBINGER_CHECK_PROJECT (harbinger-self-host-check).
// It prints no password and no token.
import { spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const keep = process.argv.includes("--keep");
const port = (name, fallback) => Number(process.env[name] || fallback);
const ports = {
  api: port("HARBINGER_CHECK_API_PORT", 18080),
  app: port("HARBINGER_CHECK_APP_PORT", 13002),
  mailpit: port("HARBINGER_CHECK_MAILPIT_PORT", 18025),
};
const api = `http://localhost:${ports.api}`;
const app = `http://localhost:${ports.app}`;
const mailpit = `http://localhost:${ports.mailpit}`;
// Its own compose project, never the example's (harbinger-self-host) or the dev stack's.
const project = process.env.HARBINGER_CHECK_PROJECT || "harbinger-self-host-check";
// The install's own addresses: every link and redirect must lead to one of these, or stay on the page.
const own = new Set([new URL(api).origin, new URL(app).origin]);

const dir = mkdtempSync(join(tmpdir(), "harbinger-self-host-"));
const envFile = join(dir, ".env");
const secret = () => randomBytes(32).toString("hex");
writeFileSync(
  envFile,
  [
    `POSTGRES_PASSWORD=${secret()}`,
    `HARBINGER_OWNER_PASSWORD=${secret()}`,
    `HARBINGER_APP_PASSWORD=${secret()}`,
    `HARBINGER_INTERNAL_TOKEN=${secret()}`,
    `HARBINGER_ENCRYPTION_KEY=k1:${randomBytes(32).toString("base64")}`,
    `API_PUBLIC_URL=${api}`,
    `APP_PUBLIC_URL=${app}`,
    "SITE_PUBLIC_URL=none",
    "DOCS_PUBLIC_URL=none",
    "SUDO_PUBLIC_URL=none",
    "WEBAUTHN_RP_ID=localhost",
    "SUDO_GATE=none",
    "TERMS_OF_SERVICE_URL=none",
    "PRIVACY_POLICY_URL=none",
    "SECURITY_POLICY_URL=none",
    "MAP_TILES_URL=none",
    "MAIL_FROM=Harbinger <hello@example.test>",
    "SMTP_URL=smtp://mailpit:1025",
    `HARBINGER_API_PORT=${ports.api}`,
    `HARBINGER_APP_PORT=${ports.app}`,
    `HARBINGER_MAILPIT_PORT=${ports.mailpit}`,
    `HARBINGER_SUBNET=${process.env.HARBINGER_CHECK_SUBNET || "172.31.84"}`,
    "",
  ].join("\n"),
  { mode: 0o600 },
);

const compose = (...args) => {
  const res = spawnSync(
    "docker",
    [
      "compose",
      "--project-name",
      project,
      "--file",
      ".deploy/compose/compose.yml",
      "--env-file",
      envFile,
      "--profile",
      "mailpit",
      ...args,
    ],
    { stdio: "inherit" },
  );
  if (res.status !== 0) throw new Error(`docker compose ${args[0]} failed`);
};

const problems = [];
const fail = (what) => {
  problems.push(what);
  console.error(`  ✗ ${what}`);
};
const pass = (what) => console.log(`  ✓ ${what}`);

// Every absolute address in a page or an email: its links, its sources, its forms' actions.
function addresses(html) {
  const found = new Set();
  for (const m of html.matchAll(/\b(?:href|src|action|content)="([^"]+)"/g)) {
    const value = m[1].replaceAll("&amp;", "&");
    if (/^https?:\/\//.test(value)) found.add(value);
  }
  return [...found];
}

function checkAddresses(where, urls) {
  const foreign = urls.filter((u) => !own.has(new URL(u).origin));
  if (foreign.length > 0) fail(`${where} links outside the install: ${foreign.join(", ")}`);
  else pass(`${where}: ${urls.length} links, every one the install's own`);
}

async function json(res) {
  const body = await res.text();
  try {
    return JSON.parse(body);
  } catch {
    return {};
  }
}

// A page of the app, its redirects followed while they stay on the app, each checked.
async function page(path, cookie) {
  let url = new URL(path, app);
  for (let hop = 0; hop < 5; hop++) {
    const res = await fetch(url, { redirect: "manual", headers: cookie ? { cookie } : {} });
    const location = res.headers.get("location");
    if (res.status >= 300 && res.status < 400 && location) {
      const next = new URL(location, url);
      if (!own.has(next.origin)) {
        fail(`${path} redirects outside the install, to ${next.origin}`);
        return;
      }
      url = next;
      continue;
    }
    const html = await res.text();
    checkAddresses(`${path} (${res.status}, at ${url.pathname})`, addresses(html));
    for (const marker of ["useharbinger", "Flagon", "localhost:3000", "localhost:3001"]) {
      if (html.includes(marker)) fail(`${path} mentions ${marker}`);
    }
    return;
  }
  fail(`${path} redirects more than five times`);
}

// A page that isn't there answers 404 itself, the not-found page with it, never a 200 that only draws one: signed in,
// at once; signed out, by way of sign-in, which says nothing of what exists.
async function missingPage(path, cookie) {
  const res = await fetch(new URL(path, app), { redirect: "manual", headers: cookie ? { cookie } : {} });
  const body = await res.text();
  const where = `${path}, signed ${cookie ? "in" : "out"}`;
  const location = res.headers.get("location");
  if (res.status === 404 && body.includes("Page not found")) {
    pass(`${where}: 404, the not-found page`);
  } else if (!cookie && res.status === 307 && location && new URL(location, app).pathname === "/login") {
    pass(`${where}: 307 to sign in`);
  } else {
    fail(`${where} answers ${res.status}${location ? ` to ${location}` : ""}, not a 404`);
  }
}

// What the API believes of X-Forwarded-For, as the reverse proxy in front sends it: "<what the client wrote>, <the
// client>". The proxy's entry is believed, so distinct clients are counted apart; what a client writes to the left of
// it never is, even when the client is on the operator's own network, so it can't dodge the limit on codes by naming
// itself anyone. CodesPerClient codes a window (services/identity), then 429.
async function forwardedFor() {
  const codes = 10;
  const ask = (xff) =>
    fetch(`${api}/sign-in-codes`, {
      method: "POST",
      headers: { "content-type": "application/json", "x-forwarded-for": xff },
      body: JSON.stringify({ email: `nobody-${randomBytes(4).toString("hex")}@example.test` }),
    }).then((res) => res.status);
  const apart = [];
  for (let i = 1; i <= codes + 1; i++) apart.push(await ask(`198.51.100.${i}`));
  if (apart.includes(429)) fail(`the proxy's entries aren't believed: ${codes + 1} clients shared one limit`);
  else pass(`${codes + 1} clients behind the proxy are counted apart`);
  const spoofed = [];
  for (let i = 1; i <= codes + 1; i++) spoofed.push(await ask(`203.0.113.${i}, 192.168.1.50`));
  if (spoofed.at(-1) !== 429) fail(`a client on the LAN named itself anyone: ${spoofed.join(" ")}`);
  else pass("a client on the LAN can't name itself anyone in X-Forwarded-For");
}

async function main() {
  console.log("Building and starting Postgres, the API, the app and Mailpit (the first build takes a while)...");
  compose("up", "--build", "--wait", "--quiet-pull");

  console.log("The API");
  const root = await json(await fetch(api));
  checkAddresses(
    "the API's root",
    Object.values(root).filter((v) => typeof v === "string" && /^https?:/.test(v)),
  );
  if ("docs_url" in root) fail("the API's root links to docs the install doesn't have");

  console.log("Signing up");
  const email = `someone-${randomBytes(4).toString("hex")}@example.test`;
  const signUp = await fetch(`${api}/sign-ups`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ email, password: `${secret()}a1`, name: "Someone New" }),
  });
  if (signUp.status !== 202) throw new Error(`sign-up answered ${signUp.status}`);
  let message;
  for (let i = 0; i < 30 && !message; i++) {
    const list = await json(await fetch(`${mailpit}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`));
    if (list.messages?.length) message = await json(await fetch(`${mailpit}/api/v1/message/${list.messages[0].ID}`));
    else await new Promise((r) => setTimeout(r, 1000));
  }
  if (!message) throw new Error("the sign-up's email never arrived");
  checkAddresses("the sign-up email", addresses(message.HTML ?? ""));
  if (`${message.HTML}${message.Text}`.includes("Flagon")) fail("the sign-up email names another install's maker");
  const code = /\b(\d{6})\b/.exec(message.Text ?? "")?.[1];
  if (!code) throw new Error("the sign-up email has no code");

  const session = await json(
    await fetch(`${api}/sessions`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ email, code }),
    }),
  );
  if (!session.token) throw new Error("the code didn't start a session");
  pass("signed up with the emailed code");

  const workspace = await fetch(`${api}/workspaces`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: `Bearer ${session.token}` },
    body: JSON.stringify({ name: "Self-hosted", slug: `self-hosted-${randomBytes(3).toString("hex")}` }),
  });
  const made = await json(workspace);
  if (workspace.status !== 201 || !made.id) throw new Error(`making a workspace answered ${workspace.status}`);
  pass("made a workspace");

  console.log("The app, signed out");
  for (const path of ["/", "/login", "/signup", "/no-such-page"]) await page(path);
  await missingPage("/no-such-page");
  console.log("The app, signed in");
  const cookie = `__Host-session=${session.token}`;
  for (const path of ["/", "/new", `/${made.slug}`, `/${made.slug}/settings`, "/settings", "/no-such-page"]) {
    await page(path, cookie);
  }
  for (const path of ["/no-such-page", "/No-Such-Page"]) await missingPage(path, cookie);
  const own = await fetch(new URL(`/${made.slug}`, app), { redirect: "manual", headers: { cookie } });
  await own.text();
  if (own.status !== 200) fail(`the workspace's own page answers ${own.status}`);
  else pass("the workspace's own page answers 200");

  console.log("Client addresses, through the API's published port");
  await forwardedFor();
}

let failed = false;
try {
  await main();
} catch (err) {
  failed = true;
  console.error(`  ✗ ${err instanceof Error ? err.message : String(err)}`);
} finally {
  if (keep) {
    console.log(`Left running: the app at ${app}, Mailpit at ${mailpit}. Stop it with:`);
    console.log(
      `  docker compose --project-name ${project} --file .deploy/compose/compose.yml --env-file ${envFile} --profile mailpit down --volumes`,
    );
  } else {
    compose("down", "--volumes", "--remove-orphans");
    rmSync(dir, { recursive: true, force: true });
  }
}
if (failed || problems.length > 0) {
  console.error(`The self-hosting example failed its check${problems.length ? `: ${problems.length} problems` : ""}.`);
  process.exit(1);
}
console.log("The self-hosting example runs, and links only to itself.");
