"use client";

import { type FormEvent, useId, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldError } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Person, personName } from "@/lib/record-life";
import { MAX_TASK_TITLE, type Task, isOpenTask, taskStatusLabel } from "@/lib/tasks";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createTask, setTaskStatus } from "./actions";
import { DueLabel } from "./due-label";

const FIELDS = ["title", "assignee_id", "due_on", "due_at"];

// One task on a record: a checkbox to complete it (or open it again), named by its title, then who has it and when
// it's due. The change shows at once; one the API refuses is put back, and a toast says why.
function TaskItem({
  workspaceId,
  task,
  now,
  people,
}: {
  workspaceId: string;
  task: Task;
  now: number;
  people: ReadonlyMap<string, Person>;
}) {
  // What was just pressed, until the page is drawn again with the task as the API has it.
  const [pressed, setPressed] = useState<boolean | null>(null);
  const titleId = `task-${task.id}-title`;
  const closed = !isOpenTask(task);
  return (
    <li className="flex items-start gap-3 border-b px-3 py-2.5 last:border-b-0">
      <Checkbox
        className="mt-0.5"
        checked={pressed ?? closed}
        aria-labelledby={titleId}
        onCheckedChange={async (on) => {
          setPressed(on);
          const res = await setTaskStatus(workspaceId, task.id, task.version, on ? "done" : "todo");
          setPressed(null);
          if (!res.ok) {
            toast.add({
              title: on ? "The task wasn't completed" : "The task wasn't reopened",
              description: res.message,
              type: "error",
            });
          }
        }}
      />
      <div className="flex min-w-0 flex-col gap-0.5">
        <span
          id={titleId}
          className={closed ? "text-sm wrap-break-word text-muted-foreground line-through" : "text-sm wrap-break-word"}
        >
          {task.title}
        </span>
        <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
          <span>{task.assignee_id ? personName(people, task.assignee_id) : "Unassigned"}</span>
          {closed ? (
            <span>{taskStatusLabel(task.status)}</span>
          ) : (
            <>
              {task.status === "doing" && <span>{taskStatusLabel(task.status)}</span>}
              <DueLabel task={task} now={now} />
            </>
          )}
        </span>
      </div>
    </li>
  );
}

// A record's tasks: open ones first, soonest due first, then the closed ones; and a row to add one inline, with who
// it's for and when it's due (a day, and a time if it has one, in the browser's zone). Added with an Idempotency-Key.
export function TasksPanel({
  workspaceId,
  object,
  recordId,
  tasks,
  now,
  members,
  meId,
}: {
  workspaceId: string;
  object: string;
  recordId: string;
  /** in the order they're listed (sortTasks) */
  tasks: readonly Task[];
  /** when the server answered, for the first drawing of when each is due */
  now: number;
  members: readonly Person[];
  meId: string | null;
}) {
  const id = useId();
  const [stamp, renew] = useIdempotencyKey();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const people = new Map(members.map((m) => [m.id, m]));
  const titleError = errorFor(failed?.errors, "title");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const el = event.currentTarget;
    const data = new FormData(el);
    data.set("zone", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
    stamp(data);
    setPending(true);
    const res = await createTask(workspaceId, object, recordId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      el.reset();
      el.querySelector<HTMLInputElement>("input[name=title]")?.focus();
      toast.add({ title: "The task is added", type: "success" });
    }
  }

  return (
    <div className="flex flex-col gap-4">
      {tasks.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No tasks yet. Add what&apos;s to be done, and who&apos;s doing it.
        </p>
      ) : (
        <ul aria-label="Tasks" className="flex flex-col rounded-lg border">
          {tasks.map((t) => (
            <TaskItem key={t.id} workspaceId={workspaceId} task={t} now={now} people={people} />
          ))}
        </ul>
      )}
      <form ref={form} onSubmit={submit} className="flex flex-col gap-3" aria-label="Add a task">
        <FailedAlert
          title="The task wasn't added"
          message={failed && formMessage(failed, FIELDS)}
          requestId={failed?.requestId}
        />
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={`${id}-title`}>New task</Label>
          <Input
            id={`${id}-title`}
            name="title"
            placeholder="What's to be done?"
            maxLength={MAX_TASK_TITLE}
            aria-invalid={titleError ? true : undefined}
            aria-describedby={titleError ? `${id}-title-error` : undefined}
          />
          <FieldError id={`${id}-title-error`}>{titleError}</FieldError>
        </div>
        <div className="grid gap-3 sm:grid-cols-[1fr_auto_auto_auto] sm:items-end">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${id}-assignee`}>For</Label>
            <NativeSelect id={`${id}-assignee`} name="assignee_id" defaultValue={meId ?? ""} className="w-full">
              <NativeSelectOption value="">Nobody yet</NativeSelectOption>
              {members.map((m) => (
                <NativeSelectOption key={m.id} value={m.id}>
                  {m.id === meId ? `${m.name} (you)` : m.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${id}-due`}>Due</Label>
            <Input id={`${id}-due`} name="due_on" type="date" className="sm:w-40" />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${id}-time`}>At</Label>
            <Input id={`${id}-time`} name="due_time" type="time" className="sm:w-32" />
          </div>
          <Button type="submit" disabled={pending}>
            {pending && <Spinner data-icon="inline-start" />}
            {pending ? "Adding…" : "Add task"}
          </Button>
        </div>
      </form>
    </div>
  );
}
