"use client";

import { useTransition } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { type Job, type JobStatus, nextStatuses, statusAction, statusLabel } from "@/lib/jobs";

import { changeStatus } from "../actions";
import { toastFailure } from "../toast-failure";

// The moves a job can make from where it is, as the API allows them: each a button, against the version the page was
// drawn with. Cancelling asks first, since it frees the technician's time; a move someone else's change got in the way
// of is refused, and the toast says why.
export function StatusButtons({ workspaceId, job }: { workspaceId: string; job: Job }) {
  const [pending, start] = useTransition();
  const moves = nextStatuses(job.status);

  function move(to: JobStatus) {
    start(async () => {
      const res = await changeStatus(workspaceId, job.id, job.version, to);
      if (!res.ok) {
        toastFailure(res, "The status didn't change");
        return;
      }
      toast.add({ title: `The job is ${statusLabel(to).toLowerCase()}`, type: "success" });
    });
  }

  if (moves.length === 0) {
    return <p className="text-sm text-muted-foreground">The work is done: nothing more to move it to.</p>;
  }
  return (
    <div className="flex flex-wrap gap-2" aria-busy={pending}>
      {moves.map((to) =>
        to === "cancelled" ? (
          <ConfirmButton
            key={to}
            label={statusAction(to)}
            variant="outline"
            size="sm"
            title={`Cancel ${job.summary}?`}
            description="Its visit is cancelled, freeing the technician's time. Reopen it later to book another."
            confirm="Cancel job"
            action={async () => {
              const res = await changeStatus(workspaceId, job.id, job.version, to);
              return res.ok ? undefined : res;
            }}
            onConfirmed={() => toast.add({ title: "The job is cancelled", type: "success" })}
          />
        ) : (
          <Button
            key={to}
            size="sm"
            variant={to === "new" ? "outline" : "default"}
            disabled={pending}
            onClick={() => move(to)}
          >
            {pending && <Spinner aria-hidden />}
            {statusAction(to)}
          </Button>
        ),
      )}
    </div>
  );
}
