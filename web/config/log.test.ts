import assert from "node:assert/strict";
import { test } from "node:test";

import { consoleFields, headerValue, logLine } from "./log.ts";

const now = new Date(Date.UTC(2026, 11, 8, 14, 23, 45, 123));

test("a log line is one line of JSON: time, level, msg, the environment and build, then the fields", () => {
  const line = logLine(
    "ERROR",
    "reading the API's OpenAPI document",
    { request_id: "abc", error: new Error("down") },
    {
      APP_ENV: "staging",
      VERSION: "0123abc",
      API_ORIGIN: "http://secret.internal",
    },
    now,
  );
  assert.equal(line.includes("\n"), false);
  assert.deepEqual(JSON.parse(line), {
    time: "2026-12-08T14:23:45.123Z",
    level: "ERROR",
    msg: "reading the API's OpenAPI document",
    env: "staging",
    version: "0123abc",
    request_id: "abc",
    error: "Error: down",
  });
  // No other setting is ever written.
  assert.equal(line.includes("secret.internal"), false);
});

test("a field never replaces the line's own, and an undefined one is left out", () => {
  const line = JSON.parse(logLine("INFO", "hi", { msg: "forged", level: "DEBUG", request_id: undefined }, {}, now));
  assert.deepEqual(line, { time: "2026-12-08T14:23:45.123Z", level: "INFO", msg: "hi" });
});

test("a console call becomes a message and fields, a multi-line error escaped into one line", () => {
  const err = Object.assign(new Error("broke\non two lines"), { digest: "123" });
  const { msg, fields } = consoleFields(["\u001b[31m ⨯\u001b[39m", err]);
  assert.equal(msg, "⨯");
  assert.equal(fields.error, "Error: broke\non two lines");
  assert.equal(fields.digest, "123");
  assert.equal(typeof fields.stack, "string");
  assert.equal(logLine("ERROR", msg, fields, {}, now).includes("\n"), false);

  assert.equal(consoleFields(["ready in", 120, { port: 3000 }]).msg, 'ready in 120 {"port":3000}');
  assert.equal(consoleFields([err]).msg, "error");
  assert.equal(consoleFields([]).msg, "log");
});

test("a header is read by its name in any case, the first of several", () => {
  assert.equal(headerValue({ "request-id": "a" }, "Request-Id"), "a");
  assert.equal(headerValue({ "request-id": ["a", "b"] }, "request-id"), "a");
  assert.equal(headerValue({}, "request-id"), undefined);
});

test("the console, once JSON, writes each line once, never a line wrapped in another", async () => {
  const lines: string[] = [];
  const saved = {
    log: console.log,
    info: console.info,
    warn: console.warn,
    error: console.error,
    debug: console.debug,
  };
  const key = Symbol.for("harbinger.log.write");
  const store = globalThis as Record<symbol, unknown>;
  const savedWrite = store[key];
  store[key] = (line: string) => lines.push(line);
  try {
    // A fresh copy of the module, as a second bundle would load it, after the console is replaced.
    const first = await import(`./log.ts?first`);
    first.jsonConsole();
    const second = await import(`./log.ts?second`);
    console.error("boom", new Error("down"));
    second.log("INFO", "hello");
    assert.equal(lines.length, 2);
    assert.equal(JSON.parse(lines[0]).msg, "boom");
    assert.equal(JSON.parse(lines[0]).level, "ERROR");
    assert.equal(JSON.parse(lines[1]).msg, "hello");
  } finally {
    Object.assign(console, saved);
    store[key] = savedWrite;
  }
});
