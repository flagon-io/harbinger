import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import type { Result } from "./result.ts";
import {
  appTopLevel,
  can,
  canManage,
  movedFromSettings,
  movedPath,
  pageLoad,
  reaches,
  roleLabel,
  rolesFor,
  workspaceAt,
  workspaceFound,
  workspaceFromList,
  workspaceThere,
} from "./workspaces.ts";

test("an address is a workspace's when its first segment is a slug, and not the app's own", () => {
  assert.deepEqual(workspaceAt("/acme"), { slug: "acme" });
  assert.deepEqual(workspaceAt("/no-such-page"), { slug: "no-such-page" });
  assert.deepEqual(workspaceAt("/acme/members/invitations"), { slug: "acme" });
  for (const path of [
    "/",
    "/settings",
    "/settings/tokens",
    "/new",
    "/login",
    "/login/expired",
    "/home",
    "/livez",
    "/sso/acme",
    "/quote/abcdefghijklmnopqrstuvwxyz",
  ]) {
    assert.equal(workspaceAt(path), null, `${path} is the app's own`);
  }
  for (const path of ["/_next/static/chunks/x.js", "/favicon.ico", "/icon.svg", "/manifest.webmanifest", "/brand/x"]) {
    assert.equal(workspaceAt(path), null, `${path} is a file`);
  }
  // No workspace could be there: not a slug.
  for (const path of ["/No-Such-Page", "/ab", "/-acme", "/acme-", `/${"a".repeat(41)}`, "/%41cme"]) {
    assert.equal(workspaceAt(path), "none", path);
  }
});

test("only a page load is asked about, never the router's navigations and prefetches", () => {
  const headers = (h: Record<string, string>) => new Headers(h);
  // The browser loading the page, and a client that doesn't say what it loads.
  assert.equal(pageLoad("GET", headers({ "sec-fetch-dest": "document", "sec-fetch-mode": "navigate" })), true);
  assert.equal(pageLoad("HEAD", headers({ "sec-fetch-dest": "document" })), true);
  assert.equal(pageLoad("GET", headers({})), true);
  // Next.js's router: a prefetch of a link in view, and a client-side navigation, each a fetch(). The proxy never
  // sees Next.js's own headers, so they decide nothing either way.
  const router = { "sec-fetch-dest": "empty", "sec-fetch-mode": "cors" };
  assert.equal(pageLoad("GET", headers({ ...router, "next-router-prefetch": "1" })), false);
  assert.equal(pageLoad("GET", headers(router)), false);
  assert.equal(pageLoad("GET", headers({ "sec-fetch-dest": "image" })), false);
  // A form's post or a server action is never a page load.
  assert.equal(pageLoad("POST", headers({ "sec-fetch-dest": "document" })), false);
});

// The proxy runs on every request, a prefetch's included: what it asks the API before answering, it asks once for
// each. It's read rather than imported (it needs Next.js): its gate asks only on a page load, and never trusts a
// header of Next.js's own, which Next.js takes off the request before the proxy sees it.
test("the proxy asks the API about a workspace only on a page load", () => {
  const proxy = readFileSync(join(import.meta.dirname, "..", "proxy.ts"), "utf8");
  const gate = proxy.slice(proxy.indexOf("async function workspaceGate("));
  const asks = gate.indexOf("await fetch(");
  assert.ok(asks > 0, "the gate asks the API");
  assert.match(gate.slice(0, asks), /if \(!pageLoad\(request\.method, request\.headers\)\) \{\s*return null;/);
  assert.doesNotMatch(proxy, /headers\.(?:has|get)\("(?:rsc|next-router-[a-z-]+|next-url)"\)/i);
});

test("the API's answer says whether there's a workspace of yours at a slug, or that it can't say", () => {
  assert.equal(workspaceThere(200, [{ slug: "acme" }]), true);
  assert.equal(workspaceThere(200, []), false);
  assert.equal(workspaceThere(401, { message: "Sign in to continue." }), null);
  assert.equal(workspaceThere(503, {}), null);
  assert.equal(workspaceThere(200, { message: "not a list" }), null);
});

// A top-level address of the app's own that the list missed would be asked for as a workspace, and the proxy would
// answer 404 for a page that's there: every folder beside /<slug>, in a route group or not, and every public folder,
// is in it, and so is every file-convention route a slug could spell.
test("every top-level address of the app's is known to be its own", () => {
  const app = join(import.meta.dirname, "..", "app");
  const routes = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      if (!entry.isDirectory()) {
        return /^(?:opengraph-image|twitter-image|icon|apple-icon)\.tsx?$/.test(entry.name)
          ? [entry.name.replace(/\.tsx?$/, "")]
          : [];
      }
      if (entry.name.startsWith("(")) return routes(join(dir, entry.name));
      // A file's address (llms.txt) has a dot, which no slug can spell.
      if (entry.name.startsWith("_") || entry.name.startsWith("[") || entry.name.includes(".")) return [];
      return [entry.name];
    });
  const publicDirs = readdirSync(join(import.meta.dirname, "..", "public"), { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name);
  const missing = [...routes(app), ...publicDirs].filter((name) => !appTopLevel.has(name));
  assert.deepEqual(missing, []);
  // Each is a slug no workspace may take.
  const tenants = readFileSync(
    join(import.meta.dirname, "..", "..", "..", "services", "tenants", "tenants.go"),
    "utf8",
  );
  const reserved = /var reserved = \[\]string\{([^}]*)\}/.exec(tenants)?.[1] ?? "";
  for (const name of appTopLevel) {
    assert.ok(reserved.includes(`"${name}"`), `${name} isn't reserved from workspaces`);
  }
});

type W = { slug: string; name: string };
const acme: W = { slug: "acme", name: "Acme" };
const globex: W = { slug: "globex", name: "Globex" };
const list = (data: W[], next?: string): Result<W[]> =>
  next ? { ok: true, status: 200, data, next } : { ok: true, status: 200, data };

test("a workspace in your list is found there, with no call of its own", () => {
  assert.deepEqual(workspaceFromList(list([acme, globex]), "globex"), { ok: true, status: 200, data: globex });
});

test("a slug that isn't in the list is asked for by itself: on a later page, or a workspace's old slug", () => {
  assert.equal(workspaceFromList(list([acme]), "initech"), null);
  assert.equal(workspaceFromList(list([]), "acme"), null);
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "initech"), null);
  // Found on the first page, it's found, however many pages follow.
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "acme")?.ok, true);
});

test("the list's failure is the answer: signed out stays 401, an outage stays an outage", () => {
  const refused: Result<W[]> = { ok: false, status: 401, error: { message: "Sign in." } };
  assert.equal(workspaceFromList(refused, "acme"), refused);
  const down: Result<W[]> = { ok: false, status: 0, error: { message: "Down." } };
  assert.equal(workspaceFromList(down, "acme"), down);
});

test("asked for by its slug: the workspace whose slug it is, then one that had it, else 404", () => {
  assert.deepEqual(workspaceFound(list([globex]), "globex"), { ok: true, status: 200, data: globex });
  // Acme had "globex" once, and Globex has taken it since: it's Globex's now.
  assert.deepEqual(workspaceFound(list([acme, globex]), "globex"), { ok: true, status: 200, data: globex });
  assert.deepEqual(workspaceFound(list([acme]), "globex"), { ok: true, status: 200, data: acme });
  assert.deepEqual(workspaceFound(list([]), "initech"), {
    ok: false,
    status: 404,
    error: { message: "There's nothing here." },
  });
  const down: Result<W[]> = { ok: false, status: 0, error: { message: "Down." } };
  assert.equal(workspaceFound(down, "acme"), down);
});

test("a moved workspace's page is the same page at its new slug", () => {
  assert.equal(movedPath("/acme", "acme", "acme-supply"), "/acme-supply");
  assert.equal(movedPath("/acme/members", "acme", "acme-supply"), "/acme-supply/members");
  assert.equal(movedPath("/acme?tab=1", "acme", "acme-supply"), "/acme-supply?tab=1");
  assert.equal(movedPath("/acmes/settings", "acme", "acme-supply"), null);
  assert.equal(movedPath("/settings", "acme", "acme-supply"), null);
});

test("a role reads as a word, and one www does not know yet as the API wrote it", () => {
  assert.equal(roleLabel("owner"), "Owner");
  assert.equal(roleLabel("admin"), "Admin");
  assert.equal(roleLabel("member"), "Member");
  assert.equal(roleLabel("billing"), "billing");
  assert.equal(roleLabel("constructor"), "constructor");
});

test("roles have what the API gives them: owners everything, admins people and the name, members nothing", () => {
  assert.equal(can("owner", "administer"), true);
  assert.equal(can("admin", "rename"), true);
  assert.equal(can("admin", "administer"), false);
  assert.equal(can("member", "manageMembers"), false);
  assert.equal(can("owner", "manageDomains"), true);
  assert.equal(can("admin", "seeDomains"), true);
  assert.equal(can("admin", "manageDomains"), false);
  assert.equal(can("member", "seeDomains"), false);
  assert.equal(can("owner", "manageAccessTokens"), true);
  assert.equal(can("admin", "manageAccessTokens"), true);
  assert.equal(can("member", "manageAccessTokens"), false);
  assert.equal(can("owner", "manageConnections"), true);
  assert.equal(can("admin", "manageConnections"), true);
  assert.equal(can("member", "manageConnections"), false);
  assert.equal(can("owner", "managePayments"), true);
  assert.equal(can("admin", "managePayments"), true);
  assert.equal(can("member", "managePayments"), false);
  assert.equal(can("owner", "shareViews"), true);
  assert.equal(can("admin", "shareViews"), true);
  assert.equal(can("member", "shareViews"), false);
  assert.equal(can("constructor", "rename"), false);
});

test("a page's audience: everyone in it, owners and admins, or owners alone; an unknown role is in none", () => {
  for (const role of ["owner", "admin", "member"]) {
    assert.equal(reaches(role), true, role);
    assert.equal(reaches(role, "everyone"), true, role);
  }
  assert.equal(reaches("owner", "managers"), true);
  assert.equal(reaches("admin", "managers"), true);
  assert.equal(reaches("member", "managers"), false);
  assert.equal(reaches("owner", "owners"), true);
  assert.equal(reaches("admin", "owners"), false);
  assert.equal(reaches("constructor"), false);
  assert.equal(reaches("constructor", "managers"), false);
});

test("only owners touch owners; admins manage admins and members; members manage nobody", () => {
  assert.equal(canManage("owner", "owner", "member"), true);
  assert.equal(canManage("admin", "member", "admin"), true);
  assert.equal(canManage("admin", "admin"), true);
  assert.equal(canManage("admin", "owner"), false);
  assert.equal(canManage("admin", "member", "owner"), false);
  assert.equal(canManage("member", "member"), false);
});

test("the roles a menu offers: what you may give, and for yourself any below your own", () => {
  assert.deepEqual(rolesFor("owner", "member", false), ["owner", "admin", "member"]);
  assert.deepEqual(rolesFor("admin", "member", false), ["admin", "member"]);
  assert.deepEqual(rolesFor("admin", "admin", true), ["admin", "member"]);
  assert.deepEqual(rolesFor("member", "member", true), ["member"]);
  assert.deepEqual(rolesFor("admin", "owner", false), ["owner"]);
});

test("a workspace's members and invitations under its settings go to the workspace's own pages", () => {
  assert.equal(movedFromSettings("/acme/settings/members"), "/acme/members");
  assert.equal(movedFromSettings("/acme/settings/invitations"), "/acme/members/invitations");
  assert.equal(movedFromSettings("/acme/settings/members/more"), "/acme/members/more");
  assert.equal(movedFromSettings("/acme/settings"), null);
  assert.equal(movedFromSettings("/acme/settings/membersx"), null);
  assert.equal(movedFromSettings("/acme/members"), null);
  assert.equal(movedFromSettings("/settings/tokens"), null);
});
