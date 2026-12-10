// The consent store: nothing allowed before a choice, Global Privacy Control and pages for children holding purposes
// off, a new policy version asking again, and evidence for every change.
import assert from "node:assert/strict";
import { test } from "node:test";

import {
  bannerVisible,
  createConsentStore,
  doNotSellLinkVisible,
  type ConsentEvidence,
  type ConsentOptions,
  type ConsentStorage,
} from "./consent.ts";

function memory(initial: string | null = null): ConsentStorage & { value: string | null } {
  const s = {
    value: initial,
    get: () => s.value,
    set: (v: string) => {
      s.value = v;
    },
  };
  return s;
}

function store(options: Partial<ConsentOptions> = {}) {
  const evidence: ConsentEvidence[] = [];
  const storage = memory();
  const s = createConsentStore({
    policyVersion: "2026-12-10",
    storage,
    browserGPC: () => false,
    now: () => new Date("2026-12-10T15:04:05.123Z"),
    onChange: (e) => evidence.push(e),
    ...options,
  });
  return { s, evidence, storage };
}

test("nothing but what's necessary is allowed before a choice, nor before it's loaded", () => {
  const { s } = store();
  assert.equal(s.allowed("necessary"), true);
  assert.equal(s.allowed("analytics"), false);
  s.acceptAll();
  assert.equal(s.allowed("analytics"), false, "not loaded yet: the server and the first render agree");
  s.load();
  assert.equal(s.allowed("analytics"), true);
});

test("accepting and rejecting are kept, and each change is evidence for the ledger", () => {
  const { s, evidence, storage } = store();
  s.load();
  s.grant(["analytics"], "banner");
  s.rejectAll("preferences");
  assert.deepEqual(
    evidence.map((e) => [e.method, e.purposes.analytics, e.purposes.advertising]),
    [
      ["banner", "granted", "unset"],
      ["preferences", "denied", "denied"],
    ],
  );
  assert.deepEqual(evidence[0], {
    purposes: { necessary: "granted", analytics: "granted", personalization: "unset", advertising: "unset" },
    policy_version: "2026-12-10",
    at: "2026-12-10T15:04:05Z",
    gpc: false,
    method: "banner",
  });
  assert.deepEqual(JSON.parse(storage.value!), {
    version: "2026-12-10",
    purposes: { analytics: "denied", personalization: "denied", advertising: "denied" },
  });
});

test("a choice that changes nothing is no evidence", () => {
  const { s, evidence } = store();
  s.load();
  s.deny(["analytics"], "banner");
  s.deny(["analytics"], "banner");
  assert.equal(evidence.length, 1);
});

test("a stored choice holds under the same policy version, and a new version asks again", () => {
  const kept = JSON.stringify({ version: "v1", purposes: { analytics: "granted" } });
  const same = store({ policyVersion: "v1", storage: memory(kept) }).s;
  same.load();
  assert.equal(same.allowed("analytics"), true);

  const next = store({ policyVersion: "v2", storage: memory(kept) }).s;
  next.load();
  next.register("analytics");
  assert.equal(next.allowed("analytics"), false);
  assert.equal(bannerVisible(next.get()), true);
});

test("a stored choice that isn't ours is ignored", () => {
  const { s } = store({ storage: memory("{not json") });
  s.load();
  assert.equal(s.get().purposes.analytics, "unset");
});

test("Global Privacy Control from the browser denies advertising, can't be undone here, and is recorded once", () => {
  const { s, evidence, storage } = store({ browserGPC: () => true });
  s.load();
  assert.equal(s.get().gpc, true);
  assert.equal(s.get().locked.advertising, "gpc");
  assert.equal(s.get().purposes.advertising, "denied");
  assert.deepEqual(
    evidence.map((e) => [e.method, e.gpc, e.purposes.advertising]),
    [["gpc", true, "denied"]],
  );
  s.acceptAll();
  assert.equal(s.allowed("advertising"), false);
  assert.equal(s.allowed("analytics"), true, "only sale and sharing: the rest is the visitor's to choose");

  // The next page, the signal already recorded: no new evidence.
  const again = store({ browserGPC: () => true, storage: memory(storage.value) });
  again.s.load();
  assert.equal(again.evidence.length, 0);
});

test("the server's Sec-GPC counts the same as the browser's", () => {
  const { s } = store({ gpc: true });
  assert.equal(s.get().purposes.advertising, "denied", "held off from the first render");
  s.load();
  assert.equal(s.get().locked.advertising, "gpc");
});

test("a page for children holds advertising and personalization off", () => {
  const { s } = store({ children: true });
  s.load();
  s.acceptAll();
  assert.equal(s.allowed("advertising"), false);
  assert.equal(s.allowed("personalization"), false);
  assert.equal(s.allowed("analytics"), true);
  assert.equal(s.get().locked.personalization, "children");
});

test("withdrawing denies everything, recorded as a withdrawal", () => {
  const { s, evidence } = store();
  s.load();
  s.acceptAll();
  s.withdraw();
  assert.equal(evidence.at(-1)!.method, "withdrawal");
  assert.equal(s.allowed("analytics"), false);
});

test("the banner shows only while a gated slot waits on a purpose not yet chosen", () => {
  const { s } = store();
  s.load();
  assert.equal(bannerVisible(s.get()), false, "no gated slot, no banner: pages without tags stay bannerless");
  const off = s.register("analytics");
  const twice = s.register("analytics");
  assert.equal(bannerVisible(s.get()), true);
  assert.deepEqual(s.get().registered, ["analytics"]);
  off();
  off();
  assert.equal(bannerVisible(s.get()), true, "one slot still waits");
  twice();
  assert.equal(bannerVisible(s.get()), false);
  s.register("analytics");
  s.deny(["analytics"], "banner");
  assert.equal(bannerVisible(s.get()), false, "chosen");
});

test("a slot waiting on a purpose that's held off doesn't bring the banner", () => {
  const { s } = store({ browserGPC: () => true });
  s.load();
  s.register("advertising");
  assert.equal(bannerVisible(s.get()), false);
});

test("the Do Not Sell or Share link shows where required and only with a tag that sells or shares", () => {
  const required = store({ notices: ["do_not_sell_or_share_link"] }).s;
  required.load();
  assert.equal(doNotSellLinkVisible(required.get()), false);
  required.register("advertising");
  assert.equal(doNotSellLinkVisible(required.get()), true);

  const notRequired = store({ notices: ["consent_before_tracking"] }).s;
  notRequired.register("advertising");
  assert.equal(doNotSellLinkVisible(notRequired.get()), false);

  const unknownPlace = store({ notices: undefined }).s;
  unknownPlace.register("advertising");
  assert.equal(doNotSellLinkVisible(unknownPlace.get()), true, "no place known: every notice");
});
