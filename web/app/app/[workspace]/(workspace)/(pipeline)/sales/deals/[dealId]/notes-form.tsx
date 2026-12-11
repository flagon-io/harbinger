"use client";

import { PencilIcon } from "lucide-react";
import { type FormEvent, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Card, CardContent } from "@harbinger/ui/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { saveNotes } from "../../actions";

// A deal's notes, changed where they're read: Edit turns them into a box to type in, Save keeps what's typed (an
// empty box clears them) and Cancel leaves them as they were. Either way the Edit button has the focus again.
export function NotesForm({
  workspaceId,
  dealId,
  notes,
  labelledBy,
}: {
  workspaceId: string;
  dealId: string;
  notes: string | null;
  /** the ID of the section's heading, which names the box */
  labelledBy: string;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [editing, setEditing] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string>();
  const box = useRef<HTMLTextAreaElement>(null);
  const edit = useRef<HTMLButtonElement>(null);
  // Whether closing the box should give the Edit button the focus back: only once it's been open, never on load.
  const opened = useRef(false);

  useEffect(() => {
    if (editing) {
      opened.current = true;
      box.current?.focus();
    } else if (opened.current) {
      edit.current?.focus();
    }
  }, [editing]);

  function close() {
    setError(undefined);
    setEditing(false);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const data = new FormData(event.currentTarget);
    stamp(data);
    const res = await saveNotes(workspaceId, dealId, data);
    setPending(false);
    if (res.ok) {
      renew();
      toast.add({ title: "Notes saved", type: "success" });
      close();
    } else {
      setError(res.errors?.description ?? res.message);
    }
  }

  if (!editing) {
    return (
      <div className="flex flex-col items-start gap-3">
        {notes ? (
          <Card className="w-full">
            <CardContent>
              <p className="wrap-break-word whitespace-pre-line">{notes}</p>
            </CardContent>
          </Card>
        ) : (
          <Empty className="border">
            <EmptyHeader>
              <EmptyTitle>No notes yet</EmptyTitle>
              <EmptyDescription>Add what the team should know about this deal.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
        <Button ref={edit} variant="outline" size="sm" onClick={() => setEditing(true)}>
          <PencilIcon aria-hidden data-icon="inline-start" />
          {notes ? "Edit notes" : "Add notes"}
        </Button>
      </div>
    );
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <Textarea
        ref={box}
        name="description"
        aria-labelledby={labelledBy}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${labelledBy}-error` : undefined}
        maxLength={10000}
        rows={6}
        defaultValue={notes ?? ""}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            close();
          }
        }}
      />
      {error && (
        <p id={`${labelledBy}-error`} className="text-sm text-destructive">
          {error}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" size="sm" onClick={close}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Save notes
        </Button>
      </div>
    </form>
  );
}
