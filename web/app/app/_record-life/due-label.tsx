"use client";

import { useSyncExternalStore } from "react";

import { type Task, dueLabel, isOpenTask, taskBucket } from "@/lib/tasks";

const subscribe = () => () => {};

/**
 * The reader's zone and words once the page is in the browser; the server, which knows neither, draws UTC in en-US,
 * and the browser puts it right as it hydrates. The time is the moment the server answered (now), for both: the page
 * was drawn for it, and is drawn again with each change.
 */
export function useReaderClock(now: number): { zone: string; now: number; locale?: string } {
  const hydrated = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  return hydrated
    ? { zone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC", now }
    : { zone: "UTC", now, locale: "en-US" };
}

// When a task is due, in words ("Tomorrow", "Today, 3:00 PM"), in the reader's zone: "Overdue" said with it, and in
// the destructive color, while it's open and its time has passed. Nothing when it isn't due.
export function DueLabel({ task, now }: { task: Pick<Task, "due_on" | "due_at" | "status">; now: number }) {
  const clock = useReaderClock(now);
  const words = dueLabel(task, clock.now, clock.zone, clock.locale);
  if (!words) {
    return null;
  }
  const overdue = isOpenTask(task) && taskBucket(task, clock.now, clock.zone) === "overdue";
  const at = task.due_at ?? task.due_on ?? undefined;
  // "Due today", "Due tomorrow"; a day keeps its capital ("Due Tue, Dec 15").
  const due = /^(Today|Tomorrow|Yesterday)/.test(words) ? words.charAt(0).toLowerCase() + words.slice(1) : words;
  return (
    <time dateTime={at} className={overdue ? "font-medium text-destructive" : undefined}>
      {overdue ? `Overdue · ${words}` : `Due ${due}`}
    </time>
  );
}
