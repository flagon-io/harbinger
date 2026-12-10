import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type DomainCheck,
  domainCheckSentence,
  EXCERPT_MAX,
  excerpt,
  pingResult,
  pingSentence,
  resultSentence,
  scimRequestName,
  scimRequestSender,
  scimSteps,
  ssoSteps,
  statusDetail,
} from "./connection-checks.ts";

test("single sign-on's checks become steps, in the API's order", () => {
  const steps = ssoSteps({
    at: "2026-12-08T09:30:00Z",
    by: "user_01kc54x3swfmn9p7jcbnq7z2mv",
    passed: false,
    pending: false,
    checks: [
      { check: "signature", title: "Signed by your provider", status: "passed", message: "It was." },
      {
        check: "audience",
        title: "For this workspace",
        status: "failed",
        message: "It's for another audience.",
        fix: "Set the provider's audience to https://app.example.com/sso/saml/x.",
      },
      { check: "clock", title: "On time", status: "skipped", message: "Not checked: an earlier step failed." },
    ],
  });
  assert.deepEqual(
    steps.map((s) => `${s.id}:${s.status}`),
    ["signature:passed", "audience:failed", "clock:skipped"],
  );
  assert.equal(
    resultSentence("Single sign-on", steps),
    "Single sign-on failed at “For this workspace”: It's for another audience. To fix: Set the provider's audience to https://app.example.com/sso/saml/x.",
  );
  assert.equal(resultSentence("Single sign-on", steps.slice(0, 1)), "Single sign-on works: its check passed.");
  assert.equal(resultSentence("Single sign-on", [steps[0], steps[0]]), "Single sign-on works: all 2 checks passed.");
});

test("directory sync's steps carry their status and time", () => {
  const steps = scimSteps({
    at: "2026-12-08T09:30:00Z",
    base_url: "https://api.example.com/workspaces/x/scim/v2",
    passed: true,
    steps: [
      { step: "users", title: "Lists users", status: "passed", http_status: 200, duration_ms: 42, message: "3 users." },
      {
        step: "domain",
        title: "Can provision",
        status: "passed",
        http_status: null,
        duration_ms: null,
        message: "Yes.",
      },
    ],
  });
  assert.equal(steps[0].detail, "200 · 42 ms");
  assert.equal(steps[1].detail, undefined);
  assert.equal(statusDetail(null, 7), "7 ms");
});

test("a directory sync request is named by what it did, never what it carried", () => {
  assert.equal(scimRequestName({ operation: "create", resource_type: "User" }), "Created a user");
  assert.equal(scimRequestName({ operation: "deactivate", resource_type: "User" }), "Deactivated a user");
  assert.equal(scimRequestName({ operation: "list", resource_type: "Schema" }), "Listed schemas");
  assert.equal(
    scimRequestName({ operation: "get", resource_type: "ServiceProviderConfig" }),
    "Read the service provider configuration",
  );
  assert.equal(
    scimRequestName({ operation: "other", resource_type: "Nonsense" }),
    "Sent another request about something else",
  );
  const tokens = { scimtoken_a: "Identity provider" };
  assert.equal(scimRequestSender({ token_id: null, test: true }, tokens), "Harbinger's test");
  assert.equal(scimRequestSender({ token_id: "scimtoken_a", test: false }, tokens), "“Identity provider”");
  assert.equal(scimRequestSender({ token_id: "scimtoken_b", test: false }, tokens), "A revoked token");
});

test("a domain's check is said in a sentence", () => {
  const c: DomainCheck = {
    result: "missing",
    checked_at: "2026-12-08T09:30:00Z",
    records: 1,
    message: "1 TXT record is at _harbinger-challenge.example.com, none with this workspace's value.",
    fix: "Publish it.",
  };
  assert.equal(
    domainCheckSentence("example.com", c),
    "example.com's record wasn't found. 1 TXT record is at _harbinger-challenge.example.com, none with this workspace's value. Publish it.",
  );
  assert.match(
    domainCheckSentence("example.com", { ...c, result: "found", fix: undefined }),
    /^example\.com's record is published\./,
  );
  assert.match(domainCheckSentence("example.com", { ...c, result: "dns_unavailable" }), /^DNS didn't answer/);
});

test("a webhook's answer is excerpted short, without control characters", () => {
  assert.equal(excerpt(null), "");
  assert.equal(excerpt('{"ok":\n\ttrue}\u0000\u001b[31m'), '{"ok": true} [31m');
  const long = "x".repeat(EXCERPT_MAX + 50);
  assert.equal(excerpt(long), `${"x".repeat(EXCERPT_MAX)}…`);
  assert.equal(excerpt("short", true), "short…");
  assert.equal(Array.from(excerpt("😀".repeat(EXCERPT_MAX + 1))).length, EXCERPT_MAX + 1);
});

test("a ping's first try is its result", () => {
  assert.equal(pingResult({}), undefined);
  const passed = pingResult({
    last_attempt: {
      outcome: "succeeded",
      response_status: 204,
      duration_ms: 31,
      response_body: "",
      response_body_truncated: false,
      error: null,
    },
  });
  assert.deepEqual(passed, { passed: true, status: 204, ms: 31, excerpt: "", error: null });
  assert.equal(pingSentence(passed!), "The ping was delivered. It answered 204 in 31 ms.");
  const failed = pingResult({
    last_attempt: {
      outcome: "failed",
      response_status: null,
      duration_ms: 10000,
      response_body: null,
      response_body_truncated: false,
      error: "timed out",
    },
  });
  assert.equal(pingSentence(failed!), "The ping failed. It didn't answer (timed out): a 2xx status is a delivery.");
});
