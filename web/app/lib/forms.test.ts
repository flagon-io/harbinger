import assert from "node:assert/strict";
import { test } from "node:test";

import {
  IDEMPOTENCY_FIELD,
  errorFor,
  formBody,
  formMessage,
  formValues,
  idempotencyHeader,
  idempotencyKey,
} from "./forms.ts";

test("a failed submit hands back what was typed, trimmed", () => {
  const form = new FormData();
  form.set("email", "  ada@example.com ");
  form.set("name", "Ada Lovelace");
  form.set("password", "correct horse battery staple");
  assert.deepEqual(formValues(form, "email", "name"), { email: "ada@example.com", name: "Ada Lovelace" });
});

test("a field the form didn't send comes back empty, and a password only if it's asked for", () => {
  const form = new FormData();
  form.set("password", "secret");
  assert.deepEqual(formValues(form, "name"), { name: "" });
});

test("an error on a field the form shows is shown there, not above the button", () => {
  const state = { message: "The given data was invalid.", errors: { email: "The email isn't an address." } };
  assert.equal(formMessage(state, ["email", "password"]), undefined);
});

test("with no field at fault, the message is the form's", () => {
  assert.equal(
    formMessage({ message: "That email or password is wrong." }, ["email"]),
    "That email or password is wrong.",
  );
  assert.equal(formMessage({ message: "m", errors: {} }, ["email"]), "m");
  assert.equal(formMessage({}, ["email"]), undefined);
});

test("an error for a field the form doesn't show still reaches the person", () => {
  const state = { message: "The given data was invalid.", errors: { email: "on email", code: "on code" } };
  assert.equal(formMessage(state, ["code"]), "on email");
});

test("an error on a list's item is the list's, shown on it", () => {
  const errors = { name: "is required", "scopes.1": "isn't a scope a token can hold" };
  assert.equal(errorFor(errors, "scopes"), "isn't a scope a token can hold");
  assert.equal(errorFor({ ...errors, scopes: "is required" }, "scopes"), "is required");
  assert.equal(errorFor(errors, "scope"), undefined);
  assert.equal(errorFor(undefined, "scopes"), undefined);
  assert.equal(formMessage({ message: "m", errors }, ["name", "scopes"]), undefined);
});

test("a retry of the same submit keeps its key; a changed one gets a new key", () => {
  let n = 0;
  const make = () => `key-${++n}`;
  const first = idempotencyKey(null, "a", make);
  assert.deepEqual(first, { body: "a", key: "key-1" });
  assert.equal(idempotencyKey(first, "a", make), first);
  assert.deepEqual(idempotencyKey(first, "b", make), { body: "b", key: "key-2" });
});

test("a form's body is compared without its key", () => {
  const form = new FormData();
  form.set("name", "Acme");
  const before = formBody(form);
  form.set(IDEMPOTENCY_FIELD, "key-1");
  assert.equal(formBody(form), before);
  form.set("name", "Acme Supply");
  assert.notEqual(formBody(form), before);
});

test("only a usable key reaches the API", () => {
  assert.deepEqual(idempotencyHeader("0193c3a4-8a4e-7c4f-9d1e-2f3a4b5c6d7e"), {
    "Idempotency-Key": "0193c3a4-8a4e-7c4f-9d1e-2f3a4b5c6d7e",
  });
  assert.deepEqual(idempotencyHeader(null), {});
  assert.deepEqual(idempotencyHeader(""), {});
  assert.deepEqual(idempotencyHeader("x".repeat(256)), {});
  assert.deepEqual(idempotencyHeader("two words"), {});
  assert.deepEqual(idempotencyHeader("line\nbreak"), {});
});

test("once an operation's ended, the same submit again is a new one, with a new key", () => {
  let n = 0;
  const make = () => `key-${++n}`;
  const first = idempotencyKey(null, "a", make);
  // Going back from the code step forgets the last submit (renew), so the same body is sent under a new key.
  assert.deepEqual(idempotencyKey(null, first.body, make), { body: "a", key: "key-2" });
});
