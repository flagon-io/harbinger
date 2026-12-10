import assert from "node:assert/strict";
import { test } from "node:test";

import {
  base64urlToBytes,
  bytesToBase64url,
  creationOptions,
  credentialJSON,
  passkeyError,
  requestOptions,
} from "./webauthn.ts";

const bytes = (...values: number[]) => new Uint8Array(values);

test("base64url round-trips any bytes, without padding, in its own alphabet", () => {
  for (const b of [bytes(), bytes(0), bytes(0xfb, 0xff), bytes(1, 2, 3, 4, 5), bytes(...Array(64).keys())]) {
    const encoded = bytesToBase64url(b);
    assert.doesNotMatch(encoded, /[+/=]/);
    assert.deepEqual(base64urlToBytes(encoded), b);
  }
  assert.equal(bytesToBase64url(bytes(0xfb, 0xff)), "-_8");
  assert.deepEqual(base64urlToBytes("-_8="), bytes(0xfb, 0xff));
  assert.equal(bytesToBase64url(bytes(1, 2, 3).buffer), "AQID");
  assert.equal(bytesToBase64url(bytes(9, 1, 2, 3, 9).subarray(1, 4)), "AQID");
});

test("anything that isn't base64url is refused", () => {
  for (const value of ["a b", "a+b", "a/b", "ab===", "é"]) {
    assert.throws(() => base64urlToBytes(value), TypeError, value);
  }
});

test("creation options carry their challenge, handle and exclusions as bytes, the rest as given", () => {
  const options = creationOptions({
    challenge: "AQID",
    rp: { id: "example.com", name: "Harbinger" },
    user: { id: "BAUG", name: "ada@example.com", displayName: "Ada" },
    pubKeyCredParams: [{ type: "public-key", alg: -7 }],
    excludeCredentials: [{ id: "BwgJ", type: "public-key", transports: ["internal"] }],
    authenticatorSelection: { residentKey: "required", userVerification: "required" },
  });
  assert.deepEqual(new Uint8Array(options.challenge as ArrayBuffer), bytes(1, 2, 3));
  assert.deepEqual(new Uint8Array(options.user.id as ArrayBuffer), bytes(4, 5, 6));
  assert.equal(options.user.name, "ada@example.com");
  assert.equal(options.rp.id, "example.com");
  assert.deepEqual(new Uint8Array(options.excludeCredentials![0].id as ArrayBuffer), bytes(7, 8, 9));
  assert.deepEqual(options.excludeCredentials![0].transports, ["internal"]);
  assert.equal(options.authenticatorSelection?.userVerification, "required");
});

test("request options carry their challenge and allowed keys as bytes; a discoverable one allows any", () => {
  const options = requestOptions({
    challenge: "AQID",
    rpId: "example.com",
    allowCredentials: [{ id: "BwgJ", type: "public-key" }],
    userVerification: "required",
  });
  assert.deepEqual(new Uint8Array(options.challenge as ArrayBuffer), bytes(1, 2, 3));
  assert.deepEqual(new Uint8Array(options.allowCredentials![0].id as ArrayBuffer), bytes(7, 8, 9));
  assert.equal(options.rpId, "example.com");
  assert.equal(requestOptions({ challenge: "AQID" }).allowCredentials, undefined);
});

test("a key's answer is its own toJSON where it has one", () => {
  const own = { id: "x", from: "the browser" };
  const answer = credentialJSON({
    id: "x",
    rawId: bytes(1).buffer,
    type: "public-key",
    response: { clientDataJSON: bytes(1).buffer },
    toJSON: () => own,
  });
  assert.equal(answer, own);
});

test("without toJSON, a new key's answer and a signature are written as base64url", () => {
  const made = credentialJSON({
    id: "AQID",
    rawId: bytes(1, 2, 3).buffer,
    type: "public-key",
    authenticatorAttachment: "platform",
    response: {
      clientDataJSON: bytes(4).buffer,
      attestationObject: bytes(5).buffer,
      getTransports: () => ["internal", "hybrid"],
    },
    getClientExtensionResults: () => ({}),
  });
  assert.deepEqual(made, {
    id: "AQID",
    rawId: "AQID",
    type: "public-key",
    authenticatorAttachment: "platform",
    clientExtensionResults: {},
    response: { clientDataJSON: "BA", attestationObject: "BQ", transports: ["internal", "hybrid"] },
  });
  const signed = credentialJSON({
    id: "AQID",
    rawId: bytes(1, 2, 3).buffer,
    type: "public-key",
    response: {
      clientDataJSON: bytes(4).buffer,
      authenticatorData: bytes(6).buffer,
      signature: bytes(7).buffer,
      userHandle: bytes(8).buffer,
    },
  });
  assert.deepEqual(signed.response, {
    clientDataJSON: "BA",
    authenticatorData: "Bg",
    signature: "Bw",
    userHandle: "CA",
  });
  assert.equal(signed.authenticatorAttachment, undefined);
});

test("the browser's errors are said for a person", () => {
  assert.match(passkeyError(new DOMException("", "NotAllowedError")), /cancelled, or took too long/);
  assert.match(passkeyError(new DOMException("", "InvalidStateError")), /already has a passkey/);
  assert.match(passkeyError(new Error("boom")), /didn't work/);
  assert.match(passkeyError("anything"), /didn't work/);
});
