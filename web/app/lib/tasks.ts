// Tasks, as the app shows them and builds what it sends: something to do, on a record or on its own, given to a member
// and due on a day or at a time. A record's page lists its own; My tasks lists the member's, bucketed by when they're
// due. Kept free of Next.js so node --test runs it as it is.

import { type RecordRef, workspacePath } from "./record-life.ts";
import { addDays, instantOf, isDate, localAt, todayIn } from "./zoned.ts";

export const TASK_STATUSES = ["todo", "doing", "done", "wont_do"] as const;

export type TaskStatus = (typeof TASK_STATUSES)[number];

/** A task as the API answers it. */
export type Task = {
  id: string;
  title: string;
  description: string;
  status: TaskStatus;
  record: RecordRef | null;
  assignee_id: string | null;
  /** the day it's due, "2027-01-05", when it's due on a day */
  due_on: string | null;
  /** the moment it's due, when it's due at a time */
  due_at: string | null;
  completed_at: string | null;
  completed_by: string | null;
  created_by: string | null;
  version: number;
  created_at: string;
  updated_at: string;
};

/** One task's answer in a batch: its HTTP status, and the task, or what went wrong. */
export type TaskBatchResult = {
  id: string;
  status: number;
  task: Task | null;
  error: { message: string; errors?: Record<string, string[]> } | null;
};

/** The most tasks a batch takes. */
export const MAX_BATCH = 100;

/** The longest title a task may have. */
export const MAX_TASK_TITLE = 200;

const STATUS_LABEL: Record<TaskStatus, string> = {
  todo: "To do",
  doing: "Doing",
  done: "Done",
  wont_do: "Won't do",
};

/** A status as people read it ("Won't do"); one the app doesn't know as the API wrote it. */
export function taskStatusLabel(status: string): string {
  return Object.hasOwn(STATUS_LABEL, status) ? STATUS_LABEL[status as TaskStatus] : status;
}

/** Whether a task is still to be done: to do, or being done. */
export function isOpenTask(task: Pick<Task, "status">): boolean {
  return task.status === "todo" || task.status === "doing";
}

/**
 * The moment a task is due, for ordering: its time, or the end of its day in zone. Infinity when it has neither, so an
 * undated task sorts last.
 */
export function dueInstant(task: Pick<Task, "due_on" | "due_at">, zone = "UTC"): number {
  if (task.due_at) {
    const at = Date.parse(task.due_at);
    if (!Number.isNaN(at)) return at;
  }
  if (task.due_on && isDate(task.due_on)) {
    return instantOf(`${task.due_on}T23:59:59`, zone);
  }
  return Number.POSITIVE_INFINITY;
}

/** The day a task is due in zone, "2027-01-05", or undefined when it isn't due. */
export function dueDay(task: Pick<Task, "due_on" | "due_at">, zone: string): string | undefined {
  if (task.due_at && !Number.isNaN(Date.parse(task.due_at))) {
    return localAt(Date.parse(task.due_at), zone).slice(0, 10);
  }
  return task.due_on && isDate(task.due_on) ? task.due_on : undefined;
}

/**
 * Tasks as a record's panel lists them: open ones first, soonest due first and undated last (oldest made first among
 * equals), then the closed ones, most recently closed first.
 */
export function sortTasks<T extends Task>(tasks: readonly T[], zone = "UTC"): T[] {
  const open = tasks.filter(isOpenTask);
  const closed = tasks.filter((t) => !isOpenTask(t));
  open.sort((a, b) => dueInstant(a, zone) - dueInstant(b, zone) || a.created_at.localeCompare(b.created_at));
  closed.sort((a, b) => (b.completed_at ?? b.updated_at).localeCompare(a.completed_at ?? a.updated_at));
  return [...open, ...closed];
}

export type TaskBucket = "overdue" | "today" | "upcoming" | "none";

/** The buckets My tasks lists, in order. */
export const TASK_BUCKETS: readonly TaskBucket[] = ["overdue", "today", "upcoming", "none"];

/**
 * When a task is due, as My tasks buckets it, at now in zone: overdue once its time has passed (or its day, for one due
 * on a day), today when it's due later today, upcoming after that, and none when it isn't due.
 */
export function taskBucket(task: Pick<Task, "due_on" | "due_at">, now: number, zone: string): TaskBucket {
  const day = dueDay(task, zone);
  if (day === undefined) {
    return "none";
  }
  const today = todayIn(zone, now);
  if (task.due_at && !Number.isNaN(Date.parse(task.due_at))) {
    if (Date.parse(task.due_at) < now) return "overdue";
    return day === today ? "today" : "upcoming";
  }
  if (day < today) return "overdue";
  return day === today ? "today" : "upcoming";
}

/** Tasks in their buckets, each soonest due first. */
export function bucketTasks<T extends Task>(tasks: readonly T[], now: number, zone: string): Record<TaskBucket, T[]> {
  const out: Record<TaskBucket, T[]> = { overdue: [], today: [], upcoming: [], none: [] };
  for (const t of sortTasks(tasks, zone)) {
    out[taskBucket(t, now, zone)].push(t);
  }
  return out;
}

/**
 * When a task is due, in words, at now in zone: "Today", "Tomorrow", "Yesterday" or the day ("Tue, Jan 5", with its
 * year when it isn't this one), and its time when it has one ("Today, 3:00 PM"). "" when it isn't due.
 */
export function dueLabel(task: Pick<Task, "due_on" | "due_at">, now: number, zone: string, locale?: string): string {
  const day = dueDay(task, zone);
  if (day === undefined) {
    return "";
  }
  const today = todayIn(zone, now);
  const words =
    day === today
      ? "Today"
      : day === addDays(today, 1)
        ? "Tomorrow"
        : day === addDays(today, -1)
          ? "Yesterday"
          : new Intl.DateTimeFormat(locale, {
              weekday: "short",
              month: "short",
              day: "numeric",
              ...(day.slice(0, 4) === today.slice(0, 4) ? {} : { year: "numeric" }),
              timeZone: "UTC",
            }).format(Date.parse(`${day}T00:00:00Z`));
  if (!task.due_at) {
    return words;
  }
  const time = new Intl.DateTimeFormat(locale, { hour: "numeric", minute: "2-digit", timeZone: zone }).format(
    Date.parse(task.due_at),
  );
  return `${words}, ${time}`;
}

/** What a task form's due fields mean: a day (due_on), a moment (due_at, the day's time in zone), or neither. */
export function dueFrom(day: string, time: string, zone: string): { due_on?: string; due_at?: string } {
  if (!isDate(day)) {
    return {};
  }
  if (!/^\d{2}:\d{2}$/.test(time)) {
    return { due_on: day };
  }
  return { due_at: new Date(instantOf(`${day}T${time}:00`, zone)).toISOString().replace(/\.\d{3}Z$/, "Z") };
}

export type FieldErrors = Record<string, string>;

/**
 * The body making a task from its form (title, assignee_id, due_on, due_time, zone), or what's wrong with it first.
 * Its record is the address it's posted to, never the body's.
 */
export function newTaskBody(form: {
  get(name: string): unknown;
}): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const get = (name: string) => {
    const v = form.get(name);
    return typeof v === "string" ? v.trim() : "";
  };
  const title = get("title");
  if (title === "") {
    return { errors: { title: "Say what's to be done." } };
  }
  if (title.length > MAX_TASK_TITLE) {
    return { errors: { title: `Keep it to ${MAX_TASK_TITLE} characters.` } };
  }
  const assignee = get("assignee_id");
  const description = get("description");
  return {
    body: {
      title,
      ...(description ? { description } : {}),
      ...(assignee ? { assignee_id: assignee } : {}),
      ...dueFrom(get("due_on"), get("due_time"), get("zone") || "UTC"),
    },
  };
}

/** The API's path for the workspace's tasks, or one of them. */
export function tasksPath(workspaceId: string, taskId?: string): string {
  const base = `${workspacePath(workspaceId)}/tasks`;
  return taskId === undefined ? base : `${base}/${encodeURIComponent(taskId)}`;
}

/** The query My tasks asks with: the caller's open tasks, a page of them. */
export function myTasksQuery(limit = 100): string {
  return `?${new URLSearchParams({ assignee: "me", status: "open", limit: String(limit) })}`;
}
