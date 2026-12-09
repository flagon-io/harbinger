#!/usr/bin/env node
// Proves the self-hosting example runs as a stranger would run it: .deploy/compose, from this checkout, with only the
// values its example.env asks for, no public site and no docs. It brings up Postgres, the API, the app and Mailpit
// under a compose project of its own, signs someone up with the code emailed to them, makes a workspace, then reads
// the API's root, the email and the app's pages, signed out and in, and fails on any link or redirect that leads
// anywhere but the install's own addresses. Then it stops everything and removes the volumes.
//
//   node scripts/self-host-check.mjs           # or: make self-host-check
//   node scripts/self-host-check.mjs --keep    # leave it running, to look around
//
// Its ports, so it runs beside `make dev`: HARBINGER_CHECK_API_PORT (18080), HARBINGER_CHECK_APP_PORT (13002) and
// HARBINGER_CHECK_MAILPIT_PORT (18025). It prints no password and no token.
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
    `API_PUBLIC_URL=${api}`,
    `APP_PUBLIC_URL=${app}`,
    "SITE_PUBLIC_URL=none",
    "DOCS_PUBLIC_URL=none",
    "TERMS_OF_SERVICE_URL=none",
    "PRIVACY_POLICY_URL=none",
    "SECURITY_POLICY_URL=none",
    "MAIL_FROM=Harbinger <hello@example.test>",
    "SMTP_URL=smtp://mailpit:1025",
    `HARBINGER_API_PORT=${ports.api}`,
    `HARBINGER_APP_PORT=${ports.app}`,
    `HARBINGER_MAILPIT_PORT=${ports.mailpit}`,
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
      "harbinger-self-host-check",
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
    for (const marker of ["useharbinger", "localhost:3000", "localhost:3001"]) {
      if (html.includes(marker)) fail(`${path} mentions ${marker}`);
    }
    return;
  }
  fail(`${path} redirects more than five times`);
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
  console.log("The app, signed in");
  const cookie = `__Host-session=${session.token}`;
  for (const path of ["/", "/new", `/${made.id}`, `/${made.id}/settings`, "/settings", "/no-such-page"]) {
    await page(path, cookie);
  }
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
      `  docker compose --project-name harbinger-self-host-check --file .deploy/compose/compose.yml --env-file ${envFile} --profile mailpit down --volumes`,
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
