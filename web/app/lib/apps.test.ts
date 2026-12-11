import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addAppsBase,
  appBody,
  appErrors,
  appsBase,
  appState,
  inUse,
  installationScopes,
  installChoices,
  installedSlugs,
  installLink,
  installPlan,
  isPlanned,
  listed,
  managesApps,
  memberName,
  oauthScopes,
  type Progress,
  progressLabel,
  reasonField,
  scopeField,
  visibilityLabel,
} from "./apps.ts";
import type { Scope } from "./tokens.ts";

const catalog: Scope[] = [
  {
    name: "user:read",
    description: "Read your account.",
    credentials: ["session", "oauth_access_token"],
    level: "user",
  },
  { name: "sessions:manage", description: "Sessions only.", credentials: ["session"], level: "user" },
  {
    name: "members:read",
    description: "List members.",
    credentials: ["session", "oauth_access_token", "installation_token"],
    level: "workspace",
  },
  { name: "members:write", description: "Change members.", credentials: ["session"], level: "workspace" },
];

test("an app may ask a person only for what an OAuth access token may hold", () => {
  assert.deepEqual(
    oauthScopes(catalog).map((s) => s.name),
    ["user:read", "members:read"],
  );
});

test("an app may ask a workspace only for workspace scopes", () => {
  assert.deepEqual(
    installationScopes(catalog).map((s) => s.name),
    ["members:read", "members:write"],
  );
});

test("a workspace's apps are under its settings", () => {
  assert.equal(appsBase("acme"), "/acme/settings/apps");
});

test("an app's state says whether it's published, and whether changes wait in a draft", () => {
  const v = { id: "v1", version: "1" };
  assert.equal(appState({ draft: v, current_version: null }), "Not published");
  assert.equal(appState({ draft: null, current_version: v }), "Version 1");
  assert.equal(appState({ draft: { id: "v2", version: "2" }, current_version: v }), "Version 1, with changes");
});

test("where an app may be installed: only on its workspace, or any", () => {
  assert.equal(visibilityLabel("private"), "Only on this workspace");
  assert.equal(visibilityLabel("public"), "Any workspace");
});

test("an app is installed from its own page once its current version asks something of a workspace", () => {
  const app = { slug: "field-scheduler", status: "active" as const, current_version: { id: "v1", version: "1" } };
  const asks = { id: "v1", installation_scopes: [{ name: "members:read", reason: "To assign visits." }] };
  assert.equal(installLink(app, [asks]), "/apps/field-scheduler/install");
  assert.equal(installLink(app, [{ id: "v1", installation_scopes: [] }]), null, "it asks nothing of a workspace");
  assert.equal(installLink({ ...app, current_version: null }, [asks]), null, "never published");
  assert.equal(installLink({ ...app, status: "suspended" }, [asks]), null, "suspended");
  assert.equal(installLink(app, [{ ...asks, id: "v2" }]), null, "only a draft asks");
});

function form(entries: [string, string][]): FormData {
  const f = new FormData();
  for (const [k, v] of entries) f.append(k, v);
  return f;
}

test("an app's form is sent as the API takes it: trimmed, filled-in URIs, each scope ticked with its reason", () => {
  const body = appBody(
    form([
      ["name", "  Field Scheduler "],
      ["description", "Plans visits."],
      ["homepage_url", ""],
      ["redirect_uris", " https://example.com/callback "],
      ["redirect_uris", ""],
      [scopeField("oauth"), "user:read"],
      [reasonField("oauth", "user:read"), " To greet you. "],
      [reasonField("oauth", "members:read"), "not ticked, so not sent"],
      [scopeField("installation"), "members:read"],
      [reasonField("installation", "members:read"), ""],
      ["webhook_url", "https://example.com/hooks"],
      ["visibility", "public"],
    ]),
  );
  assert.deepEqual(body, {
    name: "Field Scheduler",
    description: "Plans visits.",
    homepage_url: "",
    redirect_uris: ["https://example.com/callback"],
    oauth_scopes: [{ name: "user:read", reason: "To greet you." }],
    installation_scopes: [{ name: "members:read", reason: "" }],
    webhook_url: "https://example.com/hooks",
    visibility: "public",
  });
});

test("an app's visibility is private unless public is chosen", () => {
  assert.equal(appBody(form([])).visibility, "private");
  assert.equal(appBody(form([["visibility", "anything"]])).visibility, "private");
});

test("the API's errors land on the field they're about, by scope and by URI", () => {
  const body = appBody(
    form([
      ["redirect_uris", "https://a.example/cb"],
      ["redirect_uris", "http://b.example/cb"],
      [scopeField("oauth"), "user:read"],
      [scopeField("oauth"), "members:read"],
      [scopeField("installation"), "members:write"],
    ]),
  );
  assert.deepEqual(
    appErrors(
      {
        "oauth_scopes.1.reason": "is required",
        "oauth_scopes.0.name": "isn't a scope an app may ask for",
        "installation_scopes.0.reason": "is required",
        "redirect_uris.1": "must be https",
        name: "is required",
      },
      body,
    ),
    {
      [reasonField("oauth", "members:read")]: "is required",
      oauth_scopes: "user:read: isn't a scope an app may ask for",
      [reasonField("installation", "members:write")]: "is required",
      redirect_uris: "http://b.example/cb: must be https",
      name: "is required",
    },
  );
  assert.deepEqual(appErrors(undefined, body), {});
});

test("owners and admins manage a workspace's apps; members ask", () => {
  assert.ok(managesApps("owner"));
  assert.ok(managesApps("admin"));
  assert.ok(!managesApps("member"));
  assert.ok(!managesApps("anything"));
});

test("a public app installs on any of your workspaces; a private one only on the workspace that owns it", () => {
  const acme = { id: "w1", role: "owner" };
  const globex = { id: "w2", role: "member" };
  const initech = { id: "w3", role: "admin" };
  const mine = [acme, globex, initech];
  assert.deepEqual(installChoices({ visibility: "public", workspace_id: "w9" }, mine), mine);
  assert.deepEqual(installChoices({ visibility: "private", workspace_id: "w2" }, mine), [globex]);
  assert.deepEqual(installChoices({ visibility: "private", workspace_id: "w9" }, mine), [], "not one of yours");
});

test("who installed an app is named from the members, or said to be gone", () => {
  const members = [
    { id: "u1", name: "Ada", email: "ada@example.com" },
    { id: "u2", name: null, email: "grace@example.com" },
  ];
  assert.equal(memberName(members, "u1"), "Ada");
  assert.equal(memberName(members, "u2"), "grace@example.com");
  assert.equal(memberName(members, "u3"), "Someone no longer in the workspace");
  assert.equal(memberName(members, null), "Someone no longer in the workspace");
});

test("The marketplace is the workspace's, and each app's install screen is under it", () => {
  assert.equal(addAppsBase("acme"), "/acme/apps");
  assert.equal(addAppsBase("acme", "crm-bundle"), "/acme/apps/crm-bundle");
});

test("installing lists foundation apps as included, never as brought, and what's installed already apart", () => {
  const req = (slug: string, foundation = false) => ({
    slug,
    name: slug,
    foundation,
    progress: "in-development" as const,
    scopes: [],
  });
  const app = { requires: [req("contacts", true), req("pipeline"), req("quotes")] };
  const list = [
    { slug: "pipeline", by_harbinger: true, installation_id: "inst_1" },
    { slug: "quotes", by_harbinger: false, installation_id: "inst_2" },
    { slug: "contacts", by_harbinger: true, installation_id: null },
  ];
  const plan = installPlan(app, list);
  assert.deepEqual(
    plan.included.map((r) => r.slug),
    ["contacts"],
  );
  assert.deepEqual(
    plan.installed.map((r) => r.slug),
    ["pipeline"],
  );
  assert.deepEqual(
    plan.brings.map((r) => r.slug),
    ["quotes"],
    "someone else's app of the same slug isn't Harbinger's",
  );
  assert.deepEqual(plan.coming, []);
});

test("a planned app is coming, never brought or included, unless it's installed already", () => {
  const req = (slug: string, progress: Progress, foundation = false) => ({
    slug,
    name: slug,
    foundation,
    progress,
    scopes: [],
  });
  const bundle = {
    requires: [
      req("contacts", "in-development", true),
      req("invoicing", "planned", true),
      req("pipeline", "in-development"),
      req("quotes", "planned"),
      req("forecasting", "planned"),
    ],
  };
  const list = [{ slug: "forecasting", by_harbinger: true, installation_id: "inst_1" }];
  const plan = installPlan(bundle, list);
  assert.deepEqual(
    plan.coming.map((r) => r.slug),
    ["invoicing", "quotes"],
  );
  assert.deepEqual(
    plan.brings.map((r) => r.slug),
    ["pipeline"],
  );
  assert.deepEqual(
    plan.included.map((r) => r.slug),
    ["contacts"],
  );
  assert.deepEqual(
    plan.installed.map((r) => r.slug),
    ["forecasting"],
  );
  assert.equal(isPlanned({ by_harbinger: true, progress: "planned" }), true);
  assert.equal(isPlanned({ by_harbinger: true, progress: "in-development" }), false);
  assert.equal(isPlanned({ by_harbinger: true, progress: "available" }), false);
  assert.equal(isPlanned({ by_harbinger: false, progress: "" }), false);
});

test("names read as a sentence, and progress as a badge", () => {
  assert.equal(listed([]), "");
  assert.equal(listed(["Pipeline"]), "Pipeline");
  assert.equal(listed(["Pipeline", "Quotes", "CRM"]), "Pipeline, Quotes and CRM");
  assert.equal(progressLabel("planned"), "Planned");
  assert.equal(progressLabel("in-development"), "In development");
  assert.equal(progressLabel("available"), null, "a finished app needs no badge");
  assert.equal(progressLabel(""), null);
});

test("the overview and the palette show the apps installed, never one the workspace could only add", () => {
  const list = [
    { slug: "pipeline", installation_id: "inst_1" },
    { slug: "quotes", installation_id: null },
  ];
  assert.deepEqual(
    inUse(list).map((a) => a.slug),
    ["pipeline"],
  );
});

test("a workspace has the apps installed in it, never one it could only add", () => {
  const apps = [
    { slug: "pipeline", installation_id: "install_01kc54x3swfmn9p7jcbnq7z2mv" },
    { slug: "quotes", installation_id: null },
  ];
  assert.deepEqual(installedSlugs(apps), ["pipeline"]);
  assert.deepEqual(installedSlugs([]), []);
});
