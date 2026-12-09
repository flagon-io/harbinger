import assert from "node:assert/strict";
import { test } from "node:test";

import { credited, FIELD, isLogin, type LoggedChange, loginFinder, loginFromEmail, parseLog } from "./git-history.ts";

const sha = (c: string) => c.repeat(40);
const line = (...fields: string[]) => fields.join(FIELD);

test("git's log reads as changes, newest first, each subject whole", () => {
  const log = [
    line(sha("b"), "2026-12-08T17:57:31-07:00", "Ada Lovelace", "ada@example.com", "docs: fix: a typo, again"),
    line(sha("a"), "2026-12-01T09:00:00Z", "Grace Hopper", "grace@example.com", "feat: start"),
    "",
  ].join("\n");
  assert.deepEqual(parseLog(log), [
    {
      sha: sha("b"),
      date: "2026-12-08T17:57:31-07:00",
      author: "Ada Lovelace",
      email: "ada@example.com",
      subject: "docs: fix: a typo, again",
    },
    {
      sha: sha("a"),
      date: "2026-12-01T09:00:00Z",
      author: "Grace Hopper",
      email: "grace@example.com",
      subject: "feat: start",
    },
  ]);
});

test("a line that isn't a commit is left out", () => {
  assert.deepEqual(parseLog("warning: something\n\nnot-a-sha\x1f2026-12-01\n"), []);
});

test("GitHub's own addresses say who the author is", () => {
  assert.equal(loginFromEmail("12345+octocat@users.noreply.github.com"), "octocat");
  assert.equal(loginFromEmail("octocat@users.noreply.github.com"), "octocat");
  assert.equal(loginFromEmail("49699333+dependabot[bot]@users.noreply.github.com"), "dependabot[bot]");
  assert.equal(loginFromEmail("octocat@example.com"), undefined);
  assert.equal(loginFromEmail("-bad@users.noreply.github.com"), undefined);
});

test("only a username's shape is taken as one", () => {
  assert.equal(isLogin("syntaqx"), true);
  assert.equal(isLogin("flagon-bot[bot]"), true);
  assert.equal(isLogin(""), false);
  assert.equal(isLogin("two--hyphens"), false);
  assert.equal(isLogin("../../evil"), false);
  assert.equal(isLogin("<script>"), false);
});

const change = (email: string, c = "a"): LoggedChange => ({
  sha: sha(c),
  date: "2026-12-01T09:00:00Z",
  author: "Ada Lovelace",
  email,
  subject: "feat: start",
});

test("GitHub is asked once an author, and only when their address doesn't say", () => {
  const asked: string[] = [];
  const find = loginFinder((s) => {
    asked.push(s);
    return "ada\n";
  });
  assert.equal(find(change("ada@example.com", "a")), "ada");
  assert.equal(find(change("ADA@example.com", "b")), "ada");
  assert.equal(find(change("1+grace@users.noreply.github.com", "c")), "grace");
  assert.deepEqual(asked, [sha("a")]);
});

test("without GitHub, or with an answer that isn't a username, nobody: the name stands alone", () => {
  const failing = loginFinder(() => {
    throw new Error("gh: not found");
  });
  assert.equal(failing(change("ada@example.com")), undefined);
  const unknown = loginFinder(() => "");
  assert.equal(unknown(change("ada@example.com")), undefined);
  const odd = loginFinder(() => "not a login");
  assert.equal(odd(change("ada@example.com")), undefined);
});

test("a credited change carries the username, and never the email", () => {
  const withLogin = credited(change("ada@example.com"), () => "ada");
  assert.equal(withLogin.login, "ada");
  assert.equal("email" in withLogin, false);
  const without = credited(change("ada@example.com"), () => undefined);
  assert.equal("login" in without, false);
  assert.equal("email" in without, false);
});
