// A workspace's workflows and their runs, as the API answers them (GET /workspaces/{id}/workflows, /workflow-runs and
// what a form can offer, /workflow-triggers and /workflow-actions), and what their pages work out from them: a
// trigger in words, a run's state as a badge's tone, and a definition from what the form holds. Kept free of Next.js
// so node --test runs it as it is.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

export type Trigger = {
  kind: "event" | "date";
  event_types: string[];
  date_field?: string;
  offset_days?: number;
  time_of_day?: string;
  zone?: string;
  /** Whether it starts on what other workflows changed too: off, it follows people's changes alone. */
  from_workflows?: boolean;
};

export type Condition = { field: string; op: Op; value?: unknown };

export type Action = { type: string; input: Record<string, string> };

/** One of a workspace's workflows. */
export type Workflow = {
  id: string;
  name: string;
  description: string;
  status: "active" | "paused";
  /** Why it's paused when no person paused it: owner_left, its owner left, until an owner or admin turns it back on. */
  paused_reason: "owner_left" | null;
  /** The member it acts for: it does no more than they may, and it's paused when they leave. */
  owner_id: string;
  trigger: Trigger;
  conditions: Condition[];
  actions: Action[];
  definition_version: number;
  version: number;
  created_at: string;
  updated_at: string;
};

export type RunStatus = "queued" | "running" | "retrying" | "succeeded" | "failed" | "stopped";

/** One run of a workflow: the event or date that started it, and how it went. */
export type Run = {
  id: string;
  workflow_id: string;
  workflow_version: number;
  event_type: string;
  subject: string;
  status: RunStatus;
  /** The workflows whose changes started it, oldest first: empty when a person's did. */
  caused_by: string[];
  error: string;
  created_at: string;
  finished_at: string | null;
};

/** One action of a run: what it was given, what it gave back, and its attempts. */
export type Step = {
  id: string;
  position: number;
  action: string;
  status: "running" | "retrying" | "succeeded" | "failed";
  attempts: number;
  input: Record<string, string> | null;
  output: unknown;
  error: string;
  next_attempt_at: string | null;
  started_at: string;
  finished_at: string | null;
};

export type RunDetail = Run & { event: unknown; steps: Step[] };

/** An event type a trigger can follow. */
export type TriggerType = { name: string; description: string; subject: string };

/** An action's input, as the form shows it. */
export type ActionInput = { key: string; label: string; description: string; required: boolean; example: string };

/** An action a workflow can take here. */
export type ActionType = { name: string; title: string; description: string; inputs: ActionInput[] };

/** The comparisons a condition can make, each in words. */
export const ops = {
  eq: "is",
  neq: "isn't",
  gt: "is more than",
  gte: "is at least",
  lt: "is less than",
  lte: "is at most",
  contains: "contains",
  in: "is one of",
  exists: "is set",
  not_exists: "isn't set",
} as const;

export type Op = keyof typeof ops;

/** Whether op compares with nothing: a field set or not. */
export function valueless(op: Op): boolean {
  return op === "exists" || op === "not_exists";
}

export function isWorkflowId(id: string): boolean {
  return isTypeId(idPrefixes.workflow, id);
}

export function isWorkflowRunId(id: string): boolean {
  return isTypeId(idPrefixes.workflowRun, id);
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** What starts a workflow, in words: its events, or a date some days from one its events carry. */
export function triggerSummary(t: Trigger): string {
  const events = t.event_types.length === 1 ? t.event_types[0] : plural(t.event_types.length, "event type");
  if (t.kind === "event") {
    return `When ${events} happens`;
  }
  const days = t.offset_days ?? 0;
  const when = days === 0 ? "On" : `${plural(Math.abs(days), "day")} ${days < 0 ? "before" : "after"}`;
  return `${when} ${t.date_field ?? "the date"}, at ${t.time_of_day || "09:00"} ${t.zone || "UTC"}, from ${events}`;
}

/** What a workflow does, in a few words: its actions' titles, as the catalog names them. */
export function actionsSummary(actions: readonly Action[], catalog: readonly ActionType[]): string {
  return actions.map((a) => catalog.find((c) => c.name === a.type)?.title ?? a.type).join(", then ");
}

/** A run's state as its badge shows it: what's going, what's done, what's waiting, and what failed. */
export function runTone(status: RunStatus | Step["status"]): "live" | "settled" | "pending" | "failed" {
  switch (status) {
    case "succeeded":
      return "settled";
    case "failed":
      return "failed";
    case "stopped":
      return "settled";
    case "running":
      return "live";
    default:
      return "pending";
  }
}

/** A run's state, in words. */
export function runLabel(status: RunStatus | Step["status"]): string {
  return {
    queued: "Queued",
    running: "Running",
    retrying: "Retrying",
    succeeded: "Succeeded",
    failed: "Failed",
    stopped: "Stopped",
  }[status];
}

/** A condition's value as the API takes it, from what was typed: a number, true or false, or text; a list for in. */
export function conditionValue(op: Op, text: string): unknown {
  if (valueless(op)) {
    return undefined;
  }
  const one = (s: string): unknown => {
    const v = s.trim();
    if (v === "true" || v === "false") {
      return v === "true";
    }
    if (v !== "" && /^-?\d+(\.\d+)?$/.test(v)) {
      return Number(v);
    }
    return v;
  };
  if (op === "in") {
    return text
      .split(",")
      .map((s) => s.trim())
      .filter((s) => s !== "")
      .map(one);
  }
  return one(text);
}

/** A condition's value as the form shows it: what conditionValue reads back. */
export function conditionText(value: unknown): string {
  if (value === undefined || value === null) {
    return "";
  }
  return Array.isArray(value) ? value.map(String).join(", ") : String(value);
}

/** What the new workflow form holds. */
export type Draft = {
  name: string;
  description: string;
  kind: "event" | "date";
  eventType: string;
  dateField: string;
  days: string;
  direction: "before" | "after";
  timeOfDay: string;
  zone: string;
  fromWorkflows: boolean;
  conditions: { field: string; op: Op; value: string }[];
  actions: Action[];
};

/** The body of a new workflow, from the form: empty inputs and blank conditions left out. */
export function definitionFrom(d: Draft) {
  const trigger: Trigger = { kind: d.kind, event_types: d.eventType ? [d.eventType] : [] };
  if (d.kind === "date") {
    const days = Number.parseInt(d.days || "0", 10) || 0;
    trigger.date_field = d.dateField.trim();
    trigger.offset_days = d.direction === "before" ? -Math.abs(days) : Math.abs(days);
    if (d.timeOfDay) {
      trigger.time_of_day = d.timeOfDay;
    }
    if (d.zone.trim()) {
      trigger.zone = d.zone.trim();
    }
  }
  if (d.fromWorkflows) {
    trigger.from_workflows = true;
  }
  return {
    name: d.name.trim(),
    description: d.description.trim(),
    trigger,
    conditions: d.conditions
      .filter((c) => c.field.trim() !== "")
      .map((c) => {
        const value = conditionValue(c.op, c.value);
        return { field: c.field.trim(), op: c.op, ...(value === undefined ? {} : { value }) };
      }),
    actions: d.actions.map((a) => ({
      type: a.type,
      input: Object.fromEntries(Object.entries(a.input).filter(([, v]) => v.trim() !== "")),
    })),
  };
}
