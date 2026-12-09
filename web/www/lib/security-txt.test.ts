import assert from "node:assert/strict";
import { test } from "node:test";

import { securityTxt } from "./security-txt.ts";

test("security.txt names the security page and its own address in this environment, and expires within a year", () => {
  const now = new Date(Date.UTC(2026, 11, 8, 14, 23, 45));
  assert.equal(
    securityTxt("https://useharbinger.dev", now),
    [
      "Contact: https://useharbinger.dev/security",
      "Expires: 2027-06-06T00:00:00Z",
      "Preferred-Languages: en",
      "Canonical: https://useharbinger.dev/.well-known/security.txt",
      "",
    ].join("\n"),
  );
});

test("its Expires is always ahead, and never a year or more", () => {
  const now = new Date();
  const expires = Date.parse(/^Expires: (.*)$/m.exec(securityTxt("https://useharbinger.com", now))![1]);
  assert.ok(expires > now.getTime());
  assert.ok(expires - now.getTime() < 365 * 24 * 60 * 60 * 1000);
});
