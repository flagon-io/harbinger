import assert from "node:assert/strict";
import { test } from "node:test";

import {
  clientAddress,
  clientSource,
  internalToken,
  localInternalToken,
  originLock,
  originRefusal,
  parseAddress,
  proven,
  type OriginLock,
} from "./origin.ts";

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

test("where the client's address comes from is required outside local, and checked", () => {
  for (const APP_ENV of ["test", "staging", "production"]) {
    assert.throws(() => clientSource({ APP_ENV }), /^Error: CLIENT_IP_HEADER is not set: none/);
  }
  const bad: [Record<string, string>, RegExp][] = [
    [{ CLIENT_IP_HEADER: "X-Forwarded-For" }, /^Error: TRUSTED_PROXIES is not set/],
    [{ CLIENT_IP_HEADER: "X-Real IP", TRUSTED_PROXIES: "10.0.0.0/8" }, /^Error: CLIENT_IP_HEADER "X-Real IP" is not/],
    [{ CLIENT_IP_HEADER: "harbinger-client-ip", TRUSTED_PROXIES: "10.0.0.0/8" }, /^Error: CLIENT_IP_HEADER can't be/],
    [{ CLIENT_IP_HEADER: "X-Real-IP", TRUSTED_PROXIES: "10.0.0.0/8,proxy.internal" }, /^Error: TRUSTED_PROXIES entry/],
    [{ CLIENT_IP_HEADER: "X-Real-IP", TRUSTED_PROXIES: "10.0.0.0/33" }, /^Error: TRUSTED_PROXIES entry/],
    [{ CLIENT_IP_HEADER: "X-Real-IP", TRUSTED_PROXIES: "10.0.0.0/8," }, /^Error: TRUSTED_PROXIES entry/],
    [{ CLIENT_IP_HEADER: "none", TRUSTED_PROXIES: "10.0.0.0/8" }, /^Error: TRUSTED_PROXIES is set, but/],
  ];
  for (const [vars, want] of bad) {
    assert.throws(() => clientSource({ APP_ENV: "production", ...vars }), want, JSON.stringify(vars));
  }
  assert.deepEqual(clientSource({ APP_ENV: "local" }), { header: null, trustedProxies: [] });
  assert.deepEqual(clientSource({ APP_ENV: "production", CLIENT_IP_HEADER: "None" }), {
    header: null,
    trustedProxies: [],
  });
});

test("addresses parse as the API's do, IPv4-mapped ones as IPv4", () => {
  for (const good of ["203.0.113.7", "2001:db8::7", "::1", "::", "fe80::1%eth0", "1:2:3:4:5:6:7:8", "::ffff:1.2.3.4"]) {
    assert.ok(parseAddress(good), good);
  }
  assert.deepEqual(parseAddress("::ffff:192.0.2.1"), parseAddress("192.0.2.1"));
  for (const bad of ["", "nope", "1.2.3", "1.2.3.256", "01.2.3.4", "1::2::3", "1:2:3:4:5:6:7:8:9", "12345::", "::g"]) {
    assert.equal(parseAddress(bad), null, bad);
  }
});

test("each documented setup names the client it should", () => {
  const source = (CLIENT_IP_HEADER: string, TRUSTED_PROXIES?: string) =>
    clientSource({ APP_ENV: "production", CLIENT_IP_HEADER, TRUSTED_PROXIES });
  const xff = source("X-Forwarded-For", "10.0.0.0/8, 2001:db8:ff::/48");
  const cases: [string, ReturnType<typeof clientSource>, Record<string, string>, string | null][] = [
    ["none: never a header", source("none"), { "X-Forwarded-For": "198.51.100.9" }, null],
    ["a single header", source("X-Real-IP", "0.0.0.0/0,::/0"), { "X-Real-IP": " 203.0.113.7 " }, "203.0.113.7"],
    [
      "a single header, IPv6",
      source("CF-Connecting-IP", "0.0.0.0/0,::/0"),
      { "CF-Connecting-IP": "2001:db8::7" },
      "2001:db8::7",
    ],
    ["a single header that isn't an address", source("X-Real-IP", "0.0.0.0/0"), { "X-Real-IP": "nope" }, null],
    ["a single header, missing", source("X-Real-IP", "0.0.0.0/0"), {}, null],
    [
      "X-Forwarded-For: the right-most untrusted hop",
      xff,
      { "X-Forwarded-For": "198.51.100.9, 203.0.113.7, 10.0.0.9" },
      "203.0.113.7",
    ],
    ["X-Forwarded-For, every hop trusted: the left-most", xff, { "X-Forwarded-For": "10.0.0.9, 10.1.1.1" }, "10.0.0.9"],
    [
      "X-Forwarded-For, an IPv6 client behind an IPv6 proxy",
      xff,
      { "X-Forwarded-For": "2001:db8:5::7, 2001:db8:ff:1::1" },
      "2001:db8:5::7",
    ],
    ["X-Forwarded-For, garbage stops the walk", xff, { "X-Forwarded-For": "198.51.100.9, nope, 10.0.0.9" }, "10.0.0.9"],
  ];
  for (const [name, src, headers, want] of cases) {
    assert.equal(clientAddress(new Headers(headers), src), want, name);
  }
  const twice = new Headers();
  twice.append("X-Real-IP", "203.0.113.7");
  twice.append("X-Real-IP", "198.51.100.9");
  assert.equal(clientAddress(twice, source("X-Real-IP", "0.0.0.0/0")), null, "a single header, sent twice");
});

test("the internal token is required outside local, and never printed", () => {
  const token = "internal-token-0123456789abcdefghijkl";
  assert.equal(internalToken({ APP_ENV: "local" }), localInternalToken);
  assert.equal(internalToken({ APP_ENV: "production", INTERNAL_TOKEN: token }), token);
  for (const INTERNAL_TOKEN of [undefined, "", "short-token"]) {
    assert.throws(
      () => internalToken({ APP_ENV: "staging", INTERNAL_TOKEN }),
      (err: Error) =>
        /^INTERNAL_TOKEN is not set, or shorter than 32/.test(err.message) && !err.message.includes("short-"),
    );
  }
});
