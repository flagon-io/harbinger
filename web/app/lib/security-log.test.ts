import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import {
  ACTION_SENTENCES,
  actorName,
  ago,
  apiQuery,
  describe,
  exportName,
  pageHref,
  readFilter,
  type SecurityEvent,
  toCSV,
} from "./security-log.ts";

const alice = "user_01kc54x3swfmn9p7jcbnq7z2mv";
const dan = "user_01kc54x791fh78mfsbdhyrx7r1";

function event(action: string, more: Partial<SecurityEvent> = {}): SecurityEvent {
  return {
    id: "secevent_01kc5506hbfgyrwkttddy8v7gf",
    action,
    actor: { user_id: alice, app_id: null, workspace_access_token_id: null, name: "Alice", avatar_url: null },
    subjects: [],
    request_id: "req-1",
    created_at: "2026-12-08T09:30:00Z",
    ...more,
  };
}

// The canary: every action internal/securitylog defines, read from its Go source, has a sentence, and every sentence
// is for an action it defines, so a new action is never shown as its raw name, and a removed one leaves nothing behind.
test("every action the security log records has a sentence, and no other", () => {
  const source = readFileSync(
    join(import.meta.dirname, "..", "..", "..", "internal", "securitylog", "securitylog.go"),
    "utf8",
  );
  const defined = [...source.matchAll(/^\s+[A-Z]\w*\s*=\s*"([a-z_]+(?:\.[a-z_]+)+)"$/gm)].map((m) => m[1]).sort();
  assert.ok(defined.length >= 20, `only ${defined.length} actions found in securitylog.go`);
  assert.deepEqual(Object.keys(ACTION_SENTENCES).sort(), defined);
});

test("an event says what happened, naming the member it was done to, or you in your own log", () => {
  const changed = event("workspace.member.role_changed", {
    subjects: [{ type: "member", id: dan, name: "Dan" }],
  });
  assert.equal(describe(changed, { kind: "workspace" }), "Changed Dan's role");
  assert.equal(describe(changed, { kind: "user", userId: dan }), "Changed your role");
  assert.equal(
    describe(event("workspace.ownership.granted", { subjects: [{ type: "member", id: dan, name: null }] }), {
      kind: "workspace",
    }),
    "Made someone an owner",
  );
  assert.equal(describe(event("workspace.invitation.revoked"), { kind: "workspace" }), "Revoked an invitation");
  const provisioned = event("workspace.scim.member_added", {
    subjects: [
      { type: "member", id: dan, name: "Dan" },
      { type: "scim_user", id: "scimuser_01kc54x3swfmn9p7jcbnq7z2mv", name: null },
    ],
  });
  assert.equal(describe(provisioned, { kind: "workspace" }), "Added Dan by directory sync");
  assert.equal(describe(provisioned, { kind: "user", userId: dan }), "Added you by directory sync");
  assert.equal(describe(event("workspace.scim.token_created"), { kind: "workspace" }), "Made a directory sync token");
  assert.equal(describe(event("crm.deal.won"), { kind: "workspace" }), "crm.deal.won");
});

test("who acted is named, or said to be an app, a gone account or the installation", () => {
  const nobody = { user_id: null, app_id: null, workspace_access_token_id: null, name: null, avatar_url: null };
  assert.equal(actorName(event("workspace.renamed").actor), "Alice");
  assert.equal(actorName({ ...nobody, user_id: alice }), "Someone");
  assert.equal(actorName({ ...nobody, app_id: dan }), "An app");
  assert.equal(actorName(nobody), "Harbinger");
  assert.equal(
    actorName({ ...nobody, user_id: alice, name: "Alice", via: "assistant" }),
    "Alice, through the assistant",
  );
  assert.equal(
    describe(
      { ...event("workspace.assistant.action_taken"), operation: "create-workspace-team" },
      { kind: "workspace" },
    ),
    "Confirmed a change the assistant made: create-workspace-team",
  );
  assert.equal(
    actorName({ ...nobody, workspace_access_token_id: dan, name: "Nightly sync" }),
    "A workspace token: Nightly sync",
  );
  assert.equal(actorName({ ...nobody, workspace_access_token_id: dan }), "A workspace token");
  assert.equal(actorName({ ...nobody, operator_id: dan, name: "Ada" }), "An operator of this install: Ada");
  assert.equal(actorName({ ...nobody, operator_id: dan }), "An operator of this install");
  assert.equal(
    actorName({ ...nobody, workflow_id: dan, workflow_owner_id: alice, name: "Ada" }),
    "A workflow of Ada's",
  );
  assert.equal(actorName({ ...nobody, workflow_id: dan }), "A workflow");
});

test("a filter is read from the page's address, and refused where the API would refuse it", () => {
  assert.deepEqual(readFilter({ action: " Workspace.Member ", from: "2026-12-01", to: "2026-12-08" }), {
    filter: { action: "workspace.member", from: "2026-12-01", to: "2026-12-08" },
    problems: {},
  });
  assert.deepEqual(readFilter({}).filter, { action: "", from: "", to: "" });
  for (const action of ["workspace.", "workspace..member", "work space", "1workspace"]) {
    assert.ok(readFilter({ action }).problems.action, action);
  }
  assert.ok(readFilter({ from: "2026-02-30" }).problems.from);
  assert.ok(readFilter({ to: "yesterday" }).problems.to);
  assert.ok(readFilter({ from: "2026-12-08", to: "2026-12-01" }).problems.to);
  assert.deepEqual(readFilter({ from: "2026-12-08", to: "2026-12-08" }).problems, {});
});

test("a filter's days are whole days in UTC at the API, the last included", () => {
  const f = { action: "workspace.member", from: "2026-12-01", to: "2026-12-31" };
  assert.equal(
    apiQuery(f, { cursor: "abc", limit: 100 }),
    "?action=workspace.member&since=2026-12-01T00%3A00%3A00Z&until=2027-01-01T00%3A00%3A00Z&cursor=abc&limit=100",
  );
  assert.equal(apiQuery({ action: "", from: "", to: "" }), "");
  assert.equal(pageHref("/settings/security-log", { action: "", from: "", to: "" }), "/settings/security-log");
  assert.equal(
    pageHref("/acme/security-log", f, "abc"),
    "/acme/security-log?action=workspace.member&from=2026-12-01&to=2026-12-31&cursor=abc",
  );
});

test("when is said in the largest whole unit", () => {
  const now = Date.parse("2026-12-09T12:00:00Z");
  const before = (ms: number) => new Date(now - ms).toISOString();
  assert.equal(ago(before(20_000), now), "just now");
  assert.equal(ago(before(3 * 60_000), now), "3 minutes ago");
  assert.equal(ago(before(2 * 3_600_000), now), "2 hours ago");
  assert.equal(ago(before(26 * 3_600_000), now), "yesterday");
  assert.equal(ago(before(400 * 86_400_000), now), "last year");
  assert.equal(ago(before(-5_000), now), "just now");
});

test("an export as CSV has a row an event, in words, and no cell a spreadsheet would run", () => {
  const csv = toCSV(
    [
      event("workspace.member.removed", {
        actor: {
          user_id: alice,
          app_id: null,
          workspace_access_token_id: null,
          name: '=HYPERLINK("x"), "Al"',
          avatar_url: null,
        },
        subjects: [{ type: "member", id: dan, name: "Dan" }],
      }),
    ],
    { kind: "workspace" },
  );
  const [header, row, end] = csv.split("\r\n");
  assert.equal(
    header,
    "id,created_at,action,description,actor_name,actor_user_id,actor_app_id,actor_workspace_access_token_id,actor_operator_id,actor_workflow_id,actor_workflow_run_id,actor_workflow_owner_id,actor_via,operation,subjects,request_id",
  );
  assert.equal(
    row,
    `secevent_01kc5506hbfgyrwkttddy8v7gf,2026-12-08T09:30:00Z,workspace.member.removed,Removed Dan from the workspace,"'=HYPERLINK(""x""), ""Al""",${alice},,,,,,,,,member:${dan},req-1`,
  );
  assert.equal(end, "");
  assert.equal(exportName("acme", "csv", Date.parse("2026-12-09T12:00:00Z")), "acme-security-log-2026-12-09.csv");
});
