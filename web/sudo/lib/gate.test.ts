import assert from "node:assert/strict";
import { test } from "node:test";

import { createLocalJWKSet, exportJWK, generateKeyPair, SignJWT, type JWTVerifyGetKey } from "jose";

import {
  admit,
  admitAssertion,
  checkKeys,
  gateAssertion,
  gatePage,
  inNetworks,
  loadGate,
  parseNetwork,
  type Gate,
} from "./gate.ts";

const production = { APP_ENV: "production" };

test("outside local the gate must be named: unset, or a word that isn't a mode, stops the console", () => {
  assert.throws(() => loadGate(production), /SUDO_GATE is not set in production/);
  assert.throws(() => loadGate({ ...production, SUDO_GATE: "open" }), /SUDO_GATE is not none, networks or proxy/);
  assert.deepEqual(loadGate({ APP_ENV: "local" }), { mode: "none" });
  assert.deepEqual(loadGate({ ...production, SUDO_GATE: "none" }), { mode: "none" });
});

test("networks needs its networks, every one a CIDR, and never says what was set", () => {
  assert.throws(() => loadGate({ ...production, SUDO_GATE: "networks" }), /SUDO_ALLOWED_NETWORKS is not set/);
  for (const bad of ["203.0.113.7", "203.0.113.0/33", "example.com/24", "10.0.0.0/8,nope"]) {
    assert.throws(
      () => loadGate({ ...production, SUDO_GATE: "networks", SUDO_ALLOWED_NETWORKS: bad }),
      (err: Error) => /isn't a CIDR/.test(err.message) && !err.message.includes(bad),
    );
  }
  const gate = loadGate({ ...production, SUDO_GATE: "networks", SUDO_ALLOWED_NETWORKS: "192.0.2.0/32, 2001:db8::/48" });
  assert.equal(gate.mode, "networks");
});

test("proxy needs its issuer, audience, keys and header, the keys over https", () => {
  const proxy = {
    ...production,
    SUDO_GATE: "proxy",
    SUDO_GATE_ISSUER: "https://proxy.example.com",
    SUDO_GATE_AUDIENCE: "harbinger-sudo",
    SUDO_GATE_KEYS_URL: "https://proxy.example.com/keys",
    SUDO_GATE_HEADER: "X-Proxy-Assertion",
  };
  assert.deepEqual(loadGate(proxy), {
    mode: "proxy",
    issuer: "https://proxy.example.com",
    audience: "harbinger-sudo",
    keysUrl: "https://proxy.example.com/keys",
    header: "x-proxy-assertion",
  });
  for (const name of ["SUDO_GATE_ISSUER", "SUDO_GATE_AUDIENCE", "SUDO_GATE_KEYS_URL", "SUDO_GATE_HEADER"]) {
    assert.throws(() => loadGate({ ...proxy, [name]: "" }), new RegExp(`${name} is not set: SUDO_GATE=proxy needs it`));
  }
  assert.throws(
    () => loadGate({ ...proxy, SUDO_GATE_KEYS_URL: "http://proxy.example.com/keys" }),
    /SUDO_GATE_KEYS_URL is not an https URL/,
  );
  assert.throws(
    () => loadGate({ ...proxy, SUDO_GATE_HEADER: "not a header" }),
    /SUDO_GATE_HEADER is not a header name/,
  );
  // Locally and in tests, a key server on this machine may be plain HTTP.
  assert.equal(
    (loadGate({ ...proxy, APP_ENV: "test", SUDO_GATE_KEYS_URL: "http://127.0.0.1:9/keys" }) as { keysUrl: string })
      .keysUrl,
    "http://127.0.0.1:9/keys",
  );
});

test("a network holds the addresses under its prefix, IPv4 and IPv6 apart, and nobody found is out", () => {
  const networks = ["192.0.2.0/24", "2001:db8::/48"].map((n) => parseNetwork(n)!);
  assert.equal(inNetworks("192.0.2.77", networks), true);
  assert.equal(inNetworks("::ffff:192.0.2.77", networks), true);
  assert.equal(inNetworks("192.0.3.1", networks), false);
  assert.equal(inNetworks("2001:db8:0:1::5", networks), true);
  assert.equal(inNetworks("2001:db9::5", networks), false);
  assert.equal(inNetworks(null, networks), false);
  assert.equal(inNetworks("not an address", networks), false);
  assert.equal(inNetworks("192.0.2.1", [parseNetwork("192.0.2.1/32")!]), true);
  assert.equal(parseNetwork("192.0.2.1"), null, "a bare address isn't a network");
});

test("the networks gate goes by the address the console found, never a header of the caller's", async () => {
  const gate = loadGate({ ...production, SUDO_GATE: "networks", SUDO_ALLOWED_NETWORKS: "192.0.2.0/24" });
  const none = () => {
    throw new Error("no keys for this gate");
  };
  const headers = new Headers({ "X-Forwarded-For": "192.0.2.9", "Harbinger-Client-IP": "192.0.2.9" });
  assert.equal(await admit(gate, { headers, clientAddress: null }, none), "refused");
  assert.equal(await admit(gate, { headers, clientAddress: "198.51.100.1" }, none), "refused");
  assert.equal(await admit(gate, { headers, clientAddress: "192.0.2.9" }, none), "admitted");
  assert.equal(await admit({ mode: "none" }, { headers, clientAddress: null }, none), "admitted");
});

async function proxyKeys() {
  const { publicKey, privateKey } = await generateKeyPair("ES256");
  const jwk = { ...(await exportJWK(publicKey)), kid: "one", alg: "ES256" };
  const other = await generateKeyPair("ES256");
  return { privateKey, other: other.privateKey, keys: createLocalJWKSet({ keys: [jwk] }) };
}

const proxyGate = { issuer: "https://proxy.example.com", audience: "harbinger-sudo" };

function assertion(
  key: CryptoKey,
  claims: { iss?: string; aud?: string; exp?: number | string | null; kid?: string; alg?: string } = {},
) {
  const jwt = new SignJWT({})
    .setProtectedHeader({ alg: claims.alg ?? "ES256", kid: claims.kid ?? "one" })
    .setIssuedAt()
    .setIssuer(claims.iss ?? proxyGate.issuer)
    .setAudience(claims.aud ?? proxyGate.audience);
  if (claims.exp !== null) jwt.setExpirationTime(claims.exp ?? "2m");
  return jwt.sign(key);
}

test("the proxy's assertion is checked: its signature, issuer, audience and expiry, and nothing else lets one in", async () => {
  const { privateKey, other, keys } = await proxyKeys();
  assert.equal(await admitAssertion(await assertion(privateKey), proxyGate, keys), "admitted");
  assert.equal(await admitAssertion(null, proxyGate, keys), "refused", "no assertion");
  assert.equal(await admitAssertion("not.a.jwt", proxyGate, keys), "refused", "not an assertion");
  assert.equal(await admitAssertion(await assertion(other), proxyGate, keys), "refused", "another key's signature");
  assert.equal(
    await admitAssertion(await assertion(other, { kid: "two" }), proxyGate, keys),
    "refused",
    "a key the proxy doesn't publish",
  );
  assert.equal(
    await admitAssertion(await assertion(privateKey, { iss: "https://elsewhere.example.com" }), proxyGate, keys),
    "refused",
    "another issuer",
  );
  assert.equal(
    await admitAssertion(await assertion(privateKey, { aud: "another-app" }), proxyGate, keys),
    "refused",
    "another audience",
  );
  const past = Math.floor(Date.now() / 1000) - 120;
  assert.equal(await admitAssertion(await assertion(privateKey, { exp: past }), proxyGate, keys), "refused", "expired");
  assert.equal(
    await admitAssertion(await assertion(privateKey, { exp: null }), proxyGate, keys),
    "refused",
    "one that never ends",
  );
  // Within the 30 seconds' skew the API allows too.
  const justNow = Math.floor(Date.now() / 1000) - 10;
  assert.equal(await admitAssertion(await assertion(privateKey, { exp: justNow }), proxyGate, keys), "admitted");
});

test("an assertion signed with no algorithm, or one the API doesn't take, is refused", async () => {
  const { keys } = await proxyKeys();
  const unsigned = `${btoa(JSON.stringify({ alg: "none" }))}.${btoa(
    JSON.stringify({ iss: proxyGate.issuer, aud: proxyGate.audience, exp: Math.floor(Date.now() / 1000) + 60 }),
  )}.`.replace(/=/g, "");
  assert.equal(await admitAssertion(unsigned, proxyGate, keys), "refused");
  const hs = await new SignJWT({})
    .setProtectedHeader({ alg: "HS256", kid: "one" })
    .setIssuer(proxyGate.issuer)
    .setAudience(proxyGate.audience)
    .setExpirationTime("2m")
    .sign(crypto.getRandomValues(new Uint8Array(32)));
  assert.equal(await admitAssertion(hs, proxyGate, keys), "refused");
});

test("keys that can't be fetched let nothing in: the request can't be told, 503 until they answer", async () => {
  const { privateKey } = await proxyKeys();
  const down: JWTVerifyGetKey = async () => {
    throw new TypeError("fetch failed");
  };
  assert.equal(await admitAssertion(await assertion(privateKey), proxyGate, down), "unavailable");
});

test("the proxy gate reads the assertion from its own header alone, and passes it on to the API", async () => {
  const { privateKey, keys } = await proxyKeys();
  const gate: Gate = {
    mode: "proxy",
    ...proxyGate,
    keysUrl: "https://proxy.example.com/keys",
    header: "x-proxy-assertion",
  };
  const token = await assertion(privateKey);
  const elsewhere = new Headers({ "Harbinger-Gate-Assertion": token, Authorization: `Bearer ${token}` });
  assert.equal(await admit(gate, { headers: elsewhere, clientAddress: null }, () => keys), "refused");
  const named = new Headers({ "X-Proxy-Assertion": token });
  assert.equal(await admit(gate, { headers: named, clientAddress: null }, () => keys), "admitted");
  assert.equal(gateAssertion(gate, named), token);
  assert.equal(gateAssertion({ mode: "none" }, named), null);
});

test("the console won't start behind a proxy whose keys can't be fetched, and never says where they are", async () => {
  const url = "https://proxy.example.com/secret-path/keys";
  const answer = (status: number, body: unknown) => async () =>
    new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  await checkKeys(url, answer(200, { keys: [{ kty: "EC" }] }));
  for (const fetcher of [
    answer(500, {}),
    answer(200, { keys: [] }),
    answer(200, "nothing"),
    async () => {
      throw new TypeError("fetch failed");
    },
  ]) {
    await assert.rejects(checkKeys(url, fetcher as typeof fetch), (err: Error) => !err.message.includes(url));
  }
});

test("outside the gate, a plain page: no script, no style, and nothing of the console's", () => {
  for (const admission of ["refused", "unavailable"] as const) {
    const page = gatePage(admission);
    assert.match(page, /^<!DOCTYPE html>/);
    assert.match(page, /<html lang="en">/);
    assert.match(page, /<main id="content">\s*<h1>/);
    assert.doesNotMatch(page, /<script|<style|<link|style=/);
  }
});
