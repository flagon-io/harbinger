"use client";

import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { deleteWorkflow, retryRun, setWorkflowStatus } from "./actions";

// A workflow's row's actions, for owners and admins: pausing it or setting it going again, and deleting it.
export function WorkflowActions({
  workspaceId,
  workflow,
}: {
  workspaceId: string;
  workflow: { id: string; name: string; status: "active" | "paused" };
}) {
  const [pending, setPending] = useState(false);
  const pausing = workflow.status === "active";
  async function toggle() {
    setPending(true);
    const res = await setWorkflowStatus(workspaceId, workflow.id, pausing ? "paused" : "active");
    setPending(false);
    toast.add(
      res.ok
        ? { title: `${workflow.name} is ${pausing ? "paused" : "running again"}`, type: "success" }
        : { title: res.message, type: "error" },
    );
  }
  return (
    <>
      <Button
        variant="outline"
        size="sm"
        disabled={pending}
        aria-label={`${pausing ? "Pause" : "Resume"} ${workflow.name}`}
        onClick={toggle}
      >
        {pending && <Spinner aria-hidden />}
        {pausing ? "Pause" : "Resume"}
      </Button>
      <ConfirmButton
        label="Delete"
        ariaLabel={`Delete ${workflow.name}`}
        title={`Delete ${workflow.name}?`}
        description="It starts nothing more. Its runs stay listed until they're 30 days old."
        confirm="Delete workflow"
        action={async () => {
          const res = await deleteWorkflow(workspaceId, workflow.id);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => toast.add({ title: `${workflow.name} is deleted`, type: "success" })}
      />
    </>
  );
}

// A failed run's retry, for owners and admins: from the step that failed, under one Idempotency-Key per press.
export function RetryRun({ workspaceId, runId }: { workspaceId: string; runId: string }) {
  const [pending, setPending] = useState(false);
  async function retry() {
    setPending(true);
    const res = await retryRun(workspaceId, runId, crypto.randomUUID());
    setPending(false);
    toast.add(res.ok ? { title: "The run is going again", type: "success" } : { title: res.message, type: "error" });
  }
  return (
    <Button size="sm" disabled={pending} onClick={retry}>
      {pending && <Spinner aria-hidden />}
      Retry from the failed step
    </Button>
  );
}
