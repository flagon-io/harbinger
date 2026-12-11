import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Draft,
  actionsSummary,
  conditionText,
  conditionValue,
  definitionFrom,
  isWorkflowId,
  isWorkflowRunId,
  runLabel,
  runTone,
  triggerSummary,
} from "./workflows.ts";

const suffix = "01kc54x3swfmn9p7jcbnq7z2mv";

test("a workflow's and a run's IDs are theirs alone", () => {
  assert.ok(isWorkflowId(`workflow_${suffix}`));
  assert.ok(isWorkflowRunId(`workflowrun_${suffix}`));
  assert.equal(isWorkflowId(`workflowrun_${suffix}`), false);
  assert.equal(isWorkflowRunId(`workflow_${suffix}`), false);
  assert.equal(isWorkflowRunId(`workflowrun_${suffix}/..`), false);
});

test("a trigger in words: its event, or a date some days from one", () => {
  assert.equal(triggerSummary({ kind: "event", event_types: ["task.created"] }), "When task.created happens");
  assert.equal(
    triggerSummary({ kind: "event", event_types: ["task.created", "task.completed"] }),
    "When 2 event types happens",
  );
  assert.equal(
    triggerSummary({
      kind: "date",
      event_types: ["task.created"],
      date_field: "data.due_on",
      offset_days: -1,
      time_of_day: "08:30",
      zone: "America/New_York",
    }),
    "1 day before data.due_on, at 08:30 America/New_York, from task.created",
  );
  assert.equal(
    triggerSummary({ kind: "date", event_types: ["task.created"], date_field: "data.due_on", offset_days: 7 }),
    "7 days after data.due_on, at 09:00 UTC, from task.created",
  );
  assert.equal(
    triggerSummary({ kind: "date", event_types: ["task.created"], date_field: "data.due_on" }),
    "On data.due_on, at 09:00 UTC, from task.created",
  );
});

test("actions in words, by the catalog's titles, an unknown one by its name", () => {
  const catalog = [{ name: "create_task", title: "Create a task", description: "", inputs: [] }];
  assert.equal(
    actionsSummary(
      [
        { type: "create_task", input: {} },
        { type: "call_webhook", input: {} },
      ],
      catalog,
    ),
    "Create a task, then call_webhook",
  );
});

test("a run's state: done or stopped is settled, failed is danger, running is live, the rest waiting", () => {
  assert.equal(runTone("succeeded"), "settled");
  assert.equal(runTone("failed"), "failed");
  assert.equal(runTone("running"), "live");
  assert.equal(runTone("queued"), "pending");
  assert.equal(runTone("retrying"), "pending");
  assert.equal(runLabel("retrying"), "Retrying");
  assert.equal(runTone("stopped"), "settled");
  assert.equal(runLabel("stopped"), "Stopped");
});

test("a condition's value: a number, a boolean, text, a list for in, nothing to test a field is set", () => {
  assert.equal(conditionValue("eq", "42"), 42);
  assert.equal(conditionValue("gt", "-1.5"), -1.5);
  assert.equal(conditionValue("eq", "true"), true);
  assert.equal(conditionValue("eq", " member "), "member");
  assert.equal(conditionValue("eq", "007a"), "007a");
  assert.deepEqual(conditionValue("in", "owner, admin, , 3"), ["owner", "admin", 3]);
  assert.equal(conditionValue("exists", "anything"), undefined);
  assert.equal(conditionText(["owner", 3]), "owner, 3");
  assert.equal(conditionText(undefined), "");
});

test("a definition from the form: a date's offset signed, blanks left out", () => {
  const draft: Draft = {
    name: " Remind ",
    description: "",
    kind: "date",
    eventType: "task.created",
    dateField: "data.due_on",
    days: "2",
    direction: "before",
    timeOfDay: "08:00",
    zone: "",
    fromWorkflows: false,
    conditions: [
      { field: "data.role", op: "neq", value: "owner" },
      { field: " ", op: "eq", value: "dropped" },
      { field: "data.title", op: "exists", value: "x" },
    ],
    actions: [{ type: "call_webhook", input: { url: "https://hooks.example.com", extra: " " } }],
  };
  assert.deepEqual(definitionFrom(draft), {
    name: "Remind",
    description: "",
    trigger: {
      kind: "date",
      event_types: ["task.created"],
      date_field: "data.due_on",
      offset_days: -2,
      time_of_day: "08:00",
    },
    conditions: [
      { field: "data.role", op: "neq", value: "owner" },
      { field: "data.title", op: "exists" },
    ],
    actions: [{ type: "call_webhook", input: { url: "https://hooks.example.com" } }],
  });
  assert.deepEqual(definitionFrom({ ...draft, kind: "event", conditions: [] }).trigger, {
    kind: "event",
    event_types: ["task.created"],
  });
  assert.deepEqual(definitionFrom({ ...draft, kind: "event", fromWorkflows: true }).trigger, {
    kind: "event",
    event_types: ["task.created"],
    from_workflows: true,
  });
});
