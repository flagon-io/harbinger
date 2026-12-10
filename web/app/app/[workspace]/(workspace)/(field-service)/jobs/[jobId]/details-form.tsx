"use client";

import { RotateCwIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Job, jobPatch } from "@/lib/jobs";

import { updateJob } from "../actions";

const fields = ["summary", "notes"];

// The job's summary and notes in one form, Save offered once something differs from what's kept. Only what changed is
// sent, as a merge patch made against the version the page was drawn with: when someone else changed the job since,
// nothing is written over, and the form says so, with the way to the latest. The page draws a new form for each
// version.
export function DetailsForm({ workspaceId, job }: { workspaceId: string; job: Job }) {
  const router = useRouter();
  const [values, setValues] = useState({ summary: job.summary, notes: job.notes });
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const change = jobPatch(job, values);
  const unchanged = "patch" in change && Object.keys(change.patch).length === 0;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if ("errors" in change) {
      setResult({ ok: false, message: "Check the fields marked.", errors: change.errors });
      return;
    }
    setPending(true);
    const res = await updateJob(workspaceId, job.id, job.version, change.patch);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The job is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The job wasn't saved"
        message={failed && formMessage(failed, fields)}
        requestId={failed?.requestId}
      />
      <FormField id="job-summary" label="Summary" error={errorFor(failed?.errors, "summary")}>
        {(control) => (
          <Input
            {...control}
            name="summary"
            required
            maxLength={200}
            autoComplete="off"
            value={values.summary}
            onChange={(e) => setValues((v) => ({ ...v, summary: e.target.value }))}
          />
        )}
      </FormField>
      <FormField
        id="job-notes"
        label="Notes"
        description="Anything the technician should know."
        error={errorFor(failed?.errors, "notes")}
      >
        {(control) => (
          <Textarea
            {...control}
            name="notes"
            maxLength={10000}
            rows={4}
            value={values.notes}
            onChange={(e) => setValues((v) => ({ ...v, notes: e.target.value }))}
          />
        )}
      </FormField>
      <div className="flex justify-end gap-2 border-t pt-4">
        {failed && !failed.errors && (
          <Button type="button" variant="outline" onClick={() => router.refresh()} disabled={pending}>
            <RotateCwIcon aria-hidden data-icon="inline-start" />
            Reload
          </Button>
        )}
        <Button type="submit" disabled={pending || unchanged}>
          {pending && <Spinner aria-hidden />}
          Save
        </Button>
      </div>
    </form>
  );
}
