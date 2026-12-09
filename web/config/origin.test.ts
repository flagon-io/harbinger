import assert from "node:assert/strict";
import { test } from "node:test";

import { clientAddress, originLock, originRefusal, proven, type OriginLock } from "./origin.ts";

const secret = "the-proxy's-secret-0123456789abcdefghij";
const locked = (mode: string) => ({
  ORIGIN_LOCK: mode,
  ORIGIN_SECRET: secret,
  ORIGIN_SECRET_HEADER: "X-Origin-Secret",
});
const enforced: OriginLock = { mode: "enforce", secret, header: "X-Origin-Secret" };
const reported: OriginLock = { mode: "report", secret, header: "X-Origin-Secret" };
const off: OriginLock = { mode: "off", secret: "", header: "" };

/** A request as the proxy in front passes it on: its secret. */
const throughProxy = () => new Headers({ "X-Origin-Secret": secret });

test("the lock is required outside local, and the secret and its header with it, never printed", () => {
  for (const APP_ENV of ["test", "staging", "production"]) {
    assert.throws(() => originLock({ APP_ENV }), /^Error: ORIGIN_LOCK is not set: enforce, report, or off/);
  }
  assert.throws(() => originLock({ APP_ENV: "staging", ...locked("on") }), /ORIGIN_LOCK "on" is not one of/);
  assert.throws(() => originLock({ APP_ENV: "staging", ORIGIN_LOCK: "enforce" }), /^Error: ORIGIN_SECRET is not set/);
  for (const short of ["hunter2", secret.slice(0, 31)]) {
    assert.throws(
      () => originLock({ APP_ENV: "production", ...locked("report"), ORIGIN_SECRET: short }),
      (err: Error) => /shorter than 32/.test(err.message) && !err.message.includes(short),
    );
  }
  for (const header of [undefined, "", "X Origin: Secret"]) {
    assert.throws(
      () => originLock({ APP_ENV: "production", ...locked("enforce"), ORIGIN_SECRET_HEADER: header }),
      (err: Error) => /^ORIGIN_SECRET_HEADER is not a header name/.test(err.message) && !err.message.includes(secret),
    );
  }
});

test("locally it's off unless set; off is said outright elsewhere", () => {
  assert.deepEqual(originLock({ APP_ENV: "local" }), off);
  assert.deepEqual(originLock({ APP_ENV: "production", ...locked("off") }), off);
  assert.deepEqual(originLock({ APP_ENV: "staging", ...locked("enforce") }), enforced);
  assert.deepEqual(originLock({ APP_ENV: "test", ...locked("report") }), reported);
});

test("only the exact secret, in its header, proves a request came through the proxy", () => {
  assert.equal(proven(throughProxy(), enforced), true);
  assert.equal(proven(throughProxy(), off), false);
  const headers = (value: string, name = "X-Origin-Secret") => new Headers({ [name]: value });
  for (const wrong of ["", secret + "x", secret.slice(1) + "x", secret.toUpperCase()]) {
    assert.equal(proven(headers(wrong), enforced), false, wrong);
  }
  assert.equal(proven(headers(secret, "X-Secret"), enforced), false);
  const twice = new Headers();
  twice.append("X-Origin-Secret", secret);
  twice.append("X-Origin-Secret", secret);
  assert.equal(proven(twice, enforced), false);
  assert.equal(proven(new Headers(), enforced), false);
});

test("enforced, a request without the secret is refused, never kept; the probes are always served", () => {
  const around = new Headers({ "X-Real-IP": "203.0.113.7" });
  const refused = originRefusal(around, "/", enforced);
  assert.equal(refused?.status, 403);
  assert.equal(refused?.headers.get("cache-control"), "no-store");
  assert.equal(originRefusal(throughProxy(), "/", enforced), null);
  assert.equal(originRefusal(around, "/livez", enforced), null);
  assert.equal(originRefusal(around, "/readyz", enforced), null);
  assert.equal(originRefusal(around, "/", off), null);
});

test("reported, a request without the secret is served and logged, without the secret or the path", () => {
  const lines: string[] = [];
  const write = (level: string, msg: string, fields: object = {}) => {
    lines.push(JSON.stringify({ level, msg, ...fields }));
  };
  const guess = new Headers({ "X-Origin-Secret": "a-guess" });
  assert.equal(originRefusal(guess, "/private/path", reported, { request_id: "r-1" }, write), null);
  assert.deepEqual(
    lines.map((l) => JSON.parse(l) as unknown),
    [{ level: "WARN", msg: "request without the origin secret", request_id: "r-1", origin_lock: "report" }],
  );
  assert.equal(originRefusal(throughProxy(), "/", reported, {}, write), null);
  assert.equal(lines.length, 1, "through the proxy: nothing said");
  assert.ok(!lines[0].includes("a-guess") && !lines[0].includes(secret) && !lines[0].includes("/private/path"));
});

test("the client is the edge's only from a request with the secret, else Fly's, never one the client wrote", () => {
  const viaEdge = (client = "203.0.113.7") =>
    new Headers({ "X-Origin-Secret": secret, "CF-Connecting-IP": client, "Fly-Client-IP": "172.70.1.2" });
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
