import assert from "node:assert/strict";
import { test } from "node:test";

import { clientAddress, originLock, originRefusal, throughEdge, type OriginLock } from "./origin.ts";

const secret = "the-edge's-secret-0123456789abcdefghij";
const enforced: OriginLock = { mode: "enforce", secret };
const reported: OriginLock = { mode: "report", secret };
const off: OriginLock = { mode: "off", secret: "" };

/** A request as the edge passes it on: its secret, the client it names, and Fly's address for the edge. */
const viaEdge = (client = "203.0.113.7") =>
  new Headers({ "Harbinger-Origin-Secret": secret, "CF-Connecting-IP": client, "Fly-Client-IP": "172.70.1.2" });

test("the lock is required outside local and test, and the secret with it, never printed", () => {
  for (const APP_ENV of ["staging", "production"]) {
    assert.throws(() => originLock({ APP_ENV }), /ORIGIN_LOCK is not set/);
  }
  assert.throws(() => originLock({ APP_ENV: "staging", ORIGIN_LOCK: "on" }), /not one of/);
  assert.throws(() => originLock({ APP_ENV: "staging", ORIGIN_LOCK: "enforce" }), /ORIGIN_SECRET is not set/);
  for (const short of ["hunter2", secret.slice(0, 31)]) {
    assert.throws(
      () => originLock({ APP_ENV: "production", ORIGIN_LOCK: "report", ORIGIN_SECRET: short }),
      (err: Error) => /shorter than 32/.test(err.message) && !err.message.includes(short),
    );
  }
});

test("locally and under test it's off unless set; off is said outright elsewhere", () => {
  assert.deepEqual(originLock({ APP_ENV: "local" }), off);
  assert.deepEqual(originLock({ APP_ENV: "test" }), off);
  assert.deepEqual(originLock({ APP_ENV: "production", ORIGIN_LOCK: "off", ORIGIN_SECRET: secret }), off);
  assert.deepEqual(originLock({ APP_ENV: "staging", ORIGIN_LOCK: "enforce", ORIGIN_SECRET: secret }), enforced);
});

test("only the exact secret proves a request came through the edge", () => {
  assert.equal(throughEdge(viaEdge(), enforced), true);
  assert.equal(throughEdge(viaEdge(), off), false);
  const headers = (value: string) => new Headers({ "Harbinger-Origin-Secret": value });
  for (const wrong of ["", secret + "x", secret.slice(1) + "x", secret.toUpperCase()]) {
    assert.equal(throughEdge(headers(wrong), enforced), false, wrong);
  }
  const twice = new Headers();
  twice.append("Harbinger-Origin-Secret", secret);
  twice.append("Harbinger-Origin-Secret", secret);
  assert.equal(throughEdge(twice, enforced), false);
  assert.equal(throughEdge(new Headers(), enforced), false);
});

test("the client is the edge's only through the edge, else Fly's, never one the client wrote", () => {
  assert.equal(clientAddress(viaEdge(), enforced), "203.0.113.7");
  assert.equal(clientAddress(viaEdge("2001:db8::7"), reported), "2001:db8::7");
  const forged = new Headers({ "CF-Connecting-IP": "198.51.100.9", "Fly-Client-IP": "203.0.113.7" });
  assert.equal(clientAddress(forged, enforced), "203.0.113.7");
  assert.equal(clientAddress(viaEdge("198.51.100.9"), off), "172.70.1.2");
  const two = viaEdge();
  two.append("CF-Connecting-IP", "198.51.100.9");
  assert.equal(clientAddress(two, enforced), "172.70.1.2");
  assert.equal(clientAddress(new Headers({ "X-Forwarded-For": "198.51.100.9" }), enforced), null);
});

test("enforced, a request around the edge is refused, never kept; the probes are always served", () => {
  const around = new Headers({ "Fly-Client-IP": "203.0.113.7" });
  const refused = originRefusal(around, "/", enforced);
  assert.equal(refused?.status, 403);
  assert.equal(refused?.headers.get("cache-control"), "no-store");
  assert.equal(originRefusal(viaEdge(), "/", enforced), null);
  assert.equal(originRefusal(around, "/livez", enforced), null);
  assert.equal(originRefusal(around, "/readyz", enforced), null);
  assert.equal(originRefusal(around, "/", off), null);
});

test("reported, a request around the edge is served and logged, without the secret or the path", () => {
  const lines: string[] = [];
  const write = (level: string, msg: string, fields: object = {}) => {
    lines.push(JSON.stringify({ level, msg, ...fields }));
  };
  const guess = new Headers({ "Harbinger-Origin-Secret": "a-guess", "Fly-Client-IP": "203.0.113.7" });
  assert.equal(originRefusal(guess, "/private/path", reported, { request_id: "r-1" }, write), null);
  assert.deepEqual(
    lines.map((l) => JSON.parse(l) as unknown),
    [{ level: "WARN", msg: "request not through the edge", request_id: "r-1", origin_lock: "report" }],
  );
  assert.equal(originRefusal(viaEdge(), "/", reported, {}, write), null);
  assert.equal(lines.length, 1, "through the edge: nothing said");
  assert.ok(!lines[0].includes("a-guess") && !lines[0].includes(secret) && !lines[0].includes("/private/path"));
});
