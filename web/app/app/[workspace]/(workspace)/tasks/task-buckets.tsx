"use client";

import { CheckCheckIcon } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { completeTasks } from "@/app/_record-life/actions";
import { MAX_BATCH } from "@/lib/tasks";

/** A task as the list shows it: what it is, what it's on (with its page, if the app has one), and when it's due. */
export type TaskLine = {
  id: string;
  title: string;
  record?: { name: string; href?: string };
  due: string;
  overdue: boolean;
};

/** One bucket of tasks: its heading and its tasks, soonest due first. */
export type Bucket = { id: string; title: string; tasks: TaskLine[] };

// The member's open tasks in their buckets (overdue, today, upcoming, no date), each task with a checkbox that selects
// it, and a bar above them to complete the selected ones together (POST /task-batches) or select them all. Once
// they're done, focus goes to the section's heading, as the rows it was on are gone, and a toast says how many.
export function TaskBuckets({
  workspaceId,
  sectionId,
  buckets,
}: {
  workspaceId: string;
  /** the section's heading's id, where focus goes once the selected tasks are done */
  sectionId: string;
  buckets: readonly Bucket[];
}) {
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [pending, setPending] = useState(false);
  const all = buckets.flatMap((b) => b.tasks.map((t) => t.id));
  const chosen = all.filter((id) => selected.has(id));
  const every = chosen.length === all.length && all.length > 0;

  function toggle(id: string, on: boolean) {
    setSelected((s) => {
      const next = new Set(s);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  async function complete() {
    setPending(true);
    const res = await completeTasks(workspaceId, chosen.slice(0, MAX_BATCH));
    setPending(false);
    setSelected(new Set());
    document.getElementById(sectionId)?.focus();
    if (res.ok) {
      const n = res.done ?? chosen.length;
      toast.add({ title: n === 1 ? "1 task completed" : `${n} tasks completed`, type: "success" });
    } else {
      toast.add({
        title: res.done ? `${res.done} completed, ${res.failed ?? 0} not` : "The tasks weren't completed",
        description: res.message,
        type: "error",
      });
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div
        role="group"
        aria-label="Selected tasks"
        className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2"
      >
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => setSelected(every ? new Set() : new Set(all))}
          aria-pressed={every}
        >
          {every ? "Clear selection" : "Select all"}
        </Button>
        <span className="text-sm text-muted-foreground" aria-live="polite">
          {chosen.length === 0 ? "None selected" : `${chosen.length} selected`}
        </span>
        <Button
          type="button"
          size="sm"
          className="ms-auto"
          disabled={chosen.length === 0 || pending}
          onClick={complete}
        >
          {pending ? <Spinner data-icon="inline-start" /> : <CheckCheckIcon aria-hidden data-icon="inline-start" />}
          {pending ? "Completing…" : "Complete"}
        </Button>
      </div>
      {buckets
        .filter((b) => b.tasks.length > 0)
        .map((b) => (
          <section key={b.id} aria-labelledby={`bucket-${b.id}`} className="flex flex-col gap-2">
            <h3 id={`bucket-${b.id}`} className="text-sm font-medium">
              {b.title} <span className="font-normal text-muted-foreground">({b.tasks.length})</span>
            </h3>
            <ul aria-labelledby={`bucket-${b.id}`} className="flex flex-col rounded-lg border">
              {b.tasks.map((t) => {
                const titleId = `my-task-${t.id}`;
                return (
                  <li key={t.id} className="flex items-start gap-3 border-b px-3 py-2.5 last:border-b-0">
                    <Checkbox
                      className="mt-0.5"
                      checked={selected.has(t.id)}
                      aria-labelledby={titleId}
                      onCheckedChange={(on) => toggle(t.id, on)}
                    />
                    <div className="flex min-w-0 flex-col gap-0.5">
                      <span id={titleId} className="text-sm wrap-break-word">
                        {t.title}
                      </span>
                      <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                        {t.record &&
                          (t.record.href ? (
                            <Link href={t.record.href} className="underline underline-offset-4">
                              {t.record.name}
                            </Link>
                          ) : (
                            <span>{t.record.name}</span>
                          ))}
                        {t.due && (
                          <span className={t.overdue ? "font-medium text-destructive" : undefined}>
                            {t.overdue ? `Overdue · ${t.due}` : t.due}
                          </span>
                        )}
                      </span>
                    </div>
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
    </div>
  );
}
