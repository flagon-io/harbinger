import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Comment,
  type TimelineItem,
  activeMention,
  bodyParts,
  commentPath,
  entrySentence,
  insertMention,
  matchPeople,
  mentionLink,
  mentionsPath,
  parseMentions,
  plainBody,
  threadsOf,
  timelineRows,
} from "./comments.ts";

const avery = { id: "user_01kc54x3swfmn9p7jcbnq7z2mv", name: "Avery Stone" };
const support = { id: "team_01kc54x3swfmn9p7jcbnq7z2mv", name: "Support" };

const comment = (id: string, created_at: string, thread_id: string | null = null): Comment => ({
  id,
  record: { object: "customers.customer", id: "customer_1" },
  thread_id,
  author_id: avery.id,
  body: id,
  mentions: [],
  revision: 1,
  edited_at: null,
  deleted_at: null,
  created_at,
  version: 1,
});

const item = (id: string, at: string, c: Comment): TimelineItem => ({
  id,
  kind: "comment",
  occurred_at: at,
  actor_id: avery.id,
  comment: c,
  entry: null,
});

test("a mention is written as a link the API reads again, its name kept clear of the brackets", () => {
  assert.equal(mentionLink(avery), `[@Avery Stone](mention:${avery.id})`);
  assert.equal(mentionLink({ id: "user_1", name: "A [b]" }), "[@A  b](mention:user_1)");
  assert.equal(mentionLink({ id: "user_1", name: "" }), "[@someone](mention:user_1)");
});

test("a body's mentions are read once each, members and teams", () => {
  const body = `Hi ${mentionLink(avery)} and ${mentionLink(support)}, ${mentionLink(avery)} again [x](https://e.x)`;
  assert.deepEqual(parseMentions(body), [
    { kind: "user", id: avery.id },
    { kind: "team", id: support.id },
  ]);
  assert.deepEqual(parseMentions("no one [@x](mention:org_1)"), []);
});

test("a body is drawn in pieces, its mentions picked out", () => {
  assert.deepEqual(bodyParts(`Ask ${mentionLink(avery)}.`), [
    { kind: "text", text: "Ask " },
    { kind: "mention", id: avery.id, label: "Avery Stone" },
    { kind: "text", text: "." },
  ]);
  assert.deepEqual(bodyParts(""), []);
  assert.equal(plainBody(`Ask ${mentionLink(avery)}.`), "Ask @Avery Stone.");
});

test("the mention being typed is found at the caret, and replaced by a link", () => {
  assert.deepEqual(activeMention("Hi @av", 6), { start: 3, query: "av" });
  assert.deepEqual(activeMention("@", 1), { start: 0, query: "" });
  assert.deepEqual(activeMention("Hi @Avery St", 12), { start: 3, query: "Avery St" });
  assert.equal(activeMention("mail me@example.com", 19), undefined);
  assert.equal(activeMention("Hi @av\nthere", 12), undefined);
  assert.equal(activeMention(`${mentionLink(avery)} `, 10), undefined);
  assert.equal(activeMention("nothing", 7), undefined);
  const out = insertMention("Hi @av thanks", 3, 6, avery);
  assert.equal(out.text, `Hi ${mentionLink(avery)}  thanks`);
  assert.equal(out.caret, 3 + mentionLink(avery).length + 1);
});

test("a picker offers people whose names hold what's typed, a word starting with it first", () => {
  const people = [
    { id: "1", name: "Jordan Avery" },
    { id: "2", name: "Avery Stone" },
    { id: "3", name: "Kavery" },
    { id: "4", name: "Sam" },
  ];
  assert.deepEqual(
    matchPeople(people, "av").map((p) => p.id),
    ["1", "2", "3"],
  );
  assert.equal(matchPeople(people, "").length, 4);
  assert.equal(matchPeople(people, "", 2).length, 2);
});

test("comments thread under the one they answer, oldest first; an orphan stands alone", () => {
  const threads = threadsOf([
    comment("reply-2", "2026-12-03T00:00:00Z", "root"),
    comment("root", "2026-12-01T00:00:00Z"),
    comment("reply-1", "2026-12-02T00:00:00Z", "root"),
    comment("orphan", "2026-12-04T00:00:00Z", "gone"),
  ]);
  assert.deepEqual(
    threads.map((t) => [t.comment.id, t.replies.map((r) => r.id)]),
    [
      ["root", ["reply-1", "reply-2"]],
      ["orphan", []],
    ],
  );
});

test("the timeline lists threads and entries newest first, replies under their comment", () => {
  const items: TimelineItem[] = [
    item("i3", "2026-12-03T00:00:00Z", comment("c2", "2026-12-03T00:00:00Z", "c1")),
    {
      id: "i2",
      kind: "entry",
      occurred_at: "2026-12-02T00:00:00Z",
      actor_id: avery.id,
      comment: null,
      entry: { type: "task.created", data: { task_id: "task_1", title: "Call" } },
    },
    item("i1", "2026-12-01T00:00:00Z", comment("c1", "2026-12-01T00:00:00Z")),
  ];
  const rows = timelineRows(items);
  assert.deepEqual(
    rows.map((r) => r.id),
    ["i2", "i1"],
  );
  const thread = rows[1];
  assert.ok(thread.kind === "thread");
  assert.deepEqual(
    thread.thread.replies.map((r) => r.id),
    ["c2"],
  );
});

test("an entry reads as a sentence", () => {
  const people = new Map([[avery.id, avery]]);
  assert.equal(
    entrySentence({ type: "task.completed", data: { title: "Call" } }, avery.id, people),
    "Avery Stone completed “Call”",
  );
  assert.equal(
    entrySentence({ type: "task.assigned", data: { title: "Call", assignee_id: avery.id } }, null, people),
    "Someone gave “Call” to Avery Stone",
  );
  assert.equal(
    entrySentence({ type: "task.assigned", data: { assignee_id: null } }, avery.id, people),
    "Avery Stone unassigned a task",
  );
  assert.equal(entrySentence({ type: "record.merged", data: {} }, avery.id, people), "Avery Stone changed something");
  assert.equal(
    entrySentence({ type: "task.created", data: { title: "Check back" } }, null, people, {
      id: "workflow_1",
      run_id: "workflowrun_1",
      owner_id: avery.id,
    }),
    "A workflow of Avery Stone's added the task “Check back”",
  );
});

test("the comments' paths", () => {
  assert.equal(commentPath("w", "comment_1", "replies"), "/workspaces/w/comments/comment_1/replies");
  assert.equal(mentionsPath("w"), "/workspaces/w/comments?mentions=me&limit=25");
});
