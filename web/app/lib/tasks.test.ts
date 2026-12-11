import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Task,
  bucketTasks,
  dueFrom,
  dueLabel,
  isOpenTask,
  myTasksQuery,
  newTaskBody,
  sortTasks,
  taskBucket,
  taskStatusLabel,
  tasksPath,
} from "./tasks.ts";

const task = (id: string, over: Partial<Task> = {}): Task => ({
  id,
  title: id,
  description: "",
  status: "todo",
  record: null,
  assignee_id: null,
  due_on: null,
  due_at: null,
  completed_at: null,
  completed_by: null,
  created_by: null,
  version: 1,
  created_at: "2026-12-01T00:00:00Z",
  updated_at: "2026-12-01T00:00:00Z",
  ...over,
});

// Thursday, December 10, 2026, 3:00 PM in New York (20:00 UTC).
const now = Date.parse("2026-12-10T20:00:00Z");
const ny = "America/New_York";

test("statuses read as words; to do and doing are open", () => {
  assert.equal(taskStatusLabel("wont_do"), "Won't do");
  assert.equal(taskStatusLabel("todo"), "To do");
  assert.equal(taskStatusLabel("constructor"), "constructor");
  assert.ok(isOpenTask({ status: "doing" }));
  assert.ok(!isOpenTask({ status: "done" }));
});

test("a task is bucketed by when it's due, in the reader's zone", () => {
  assert.equal(taskBucket({ due_on: "2026-12-09", due_at: null }, now, ny), "overdue");
  assert.equal(taskBucket({ due_on: "2026-12-10", due_at: null }, now, ny), "today");
  assert.equal(taskBucket({ due_on: "2026-12-11", due_at: null }, now, ny), "upcoming");
  assert.equal(taskBucket({ due_on: null, due_at: null }, now, ny), "none");
  // Due at 2 PM today, now past: overdue; at 6 PM: today.
  assert.equal(taskBucket({ due_on: null, due_at: "2026-12-10T19:00:00Z" }, now, ny), "overdue");
  assert.equal(taskBucket({ due_on: null, due_at: "2026-12-10T23:00:00Z" }, now, ny), "today");
  // 2 AM UTC on the 11th is still the 10th in New York, and the 11th in UTC.
  assert.equal(taskBucket({ due_on: null, due_at: "2026-12-11T02:00:00Z" }, now, ny), "today");
  assert.equal(taskBucket({ due_on: null, due_at: "2026-12-11T02:00:00Z" }, now, "UTC"), "upcoming");
});

test("buckets list their tasks soonest first", () => {
  const b = bucketTasks(
    [
      task("later", { due_on: "2026-12-20" }),
      task("undated"),
      task("soon", { due_on: "2026-12-12" }),
      task("late", { due_on: "2026-12-01" }),
      task("today-at", { due_at: "2026-12-10T22:00:00Z" }),
      task("today-on", { due_on: "2026-12-10" }),
    ],
    now,
    ny,
  );
  assert.deepEqual(
    b.overdue.map((t) => t.id),
    ["late"],
  );
  assert.deepEqual(
    b.today.map((t) => t.id),
    ["today-at", "today-on"],
  );
  assert.deepEqual(
    b.upcoming.map((t) => t.id),
    ["soon", "later"],
  );
  assert.deepEqual(
    b.none.map((t) => t.id),
    ["undated"],
  );
});

test("a record's tasks list open first by due, undated last, then the closed, latest closed first", () => {
  const sorted = sortTasks([
    task("done-early", { status: "done", completed_at: "2026-12-02T00:00:00Z" }),
    task("undated"),
    task("due", { due_on: "2026-12-12" }),
    task("done-late", { status: "wont_do", completed_at: "2026-12-05T00:00:00Z" }),
    task("doing", { status: "doing", due_at: "2026-12-11T09:00:00Z" }),
  ]);
  assert.deepEqual(
    sorted.map((t) => t.id),
    ["doing", "due", "undated", "done-late", "done-early"],
  );
});

test("when a task is due reads as words", () => {
  assert.equal(dueLabel({ due_on: "2026-12-10", due_at: null }, now, ny, "en-US"), "Today");
  assert.equal(dueLabel({ due_on: "2026-12-11", due_at: null }, now, ny, "en-US"), "Tomorrow");
  assert.equal(dueLabel({ due_on: "2026-12-09", due_at: null }, now, ny, "en-US"), "Yesterday");
  assert.equal(dueLabel({ due_on: "2026-12-15", due_at: null }, now, ny, "en-US"), "Tue, Dec 15");
  assert.equal(dueLabel({ due_on: "2027-01-05", due_at: null }, now, ny, "en-US"), "Tue, Jan 5, 2027");
  assert.equal(dueLabel({ due_on: null, due_at: "2026-12-10T23:00:00Z" }, now, ny, "en-US"), "Today, 6:00 PM");
  assert.equal(dueLabel({ due_on: null, due_at: null }, now, ny, "en-US"), "");
});

test("a form's due day and time are a day, or a moment in the reader's zone", () => {
  assert.deepEqual(dueFrom("2026-12-11", "", ny), { due_on: "2026-12-11" });
  assert.deepEqual(dueFrom("2026-12-11", "09:30", ny), { due_at: "2026-12-11T14:30:00Z" });
  assert.deepEqual(dueFrom("", "09:30", ny), {});
  assert.deepEqual(dueFrom("2026-02-30", "", ny), {});
});

test("a task's form makes its body, or says what's wrong", () => {
  const form = new FormData();
  form.set("title", "  Call about the gate ");
  form.set("assignee_id", "user_1");
  form.set("due_on", "2026-12-11");
  form.set("due_time", "");
  form.set("zone", ny);
  assert.deepEqual(newTaskBody(form), {
    body: { title: "Call about the gate", assignee_id: "user_1", due_on: "2026-12-11" },
  });
  const empty = new FormData();
  empty.set("title", " ");
  assert.deepEqual(newTaskBody(empty), { errors: { title: "Say what's to be done." } });
  const long = new FormData();
  long.set("title", "x".repeat(201));
  assert.ok("errors" in newTaskBody(long));
});

test("the tasks' paths and My tasks' query", () => {
  assert.equal(tasksPath("workspace_1"), "/workspaces/workspace_1/tasks");
  assert.equal(tasksPath("workspace_1", "task_1"), "/workspaces/workspace_1/tasks/task_1");
  assert.equal(myTasksQuery(), "?assignee=me&status=open&limit=100");
});
