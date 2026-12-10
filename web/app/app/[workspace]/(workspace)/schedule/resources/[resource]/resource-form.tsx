"use client";

import { RotateCwIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Member } from "@/lib/api";
import { formMessage } from "@/lib/forms";
import { type Resource, resourceFields, resourcePatch } from "@/lib/schedule";

import { updateResource } from "../../actions";
import { ResourceFieldset } from "../resource-fieldset";

const fields = ["name", "user_id", "calendar"];

// The resource's details in one form, Save offered once something differs from what's kept. Only what changed is
// sent, as a merge patch made against the version the page was drawn with, its calendar whole, closed dates kept: when
// someone else changed the resource since, nothing is written over, and the form says so, with the way to the latest.
// The page draws a new form for each version.
export function ResourceForm({
  workspaceId,
  resource,
  members,
}: {
  workspaceId: string;
  resource: Resource;
  members: readonly Member[];
}) {
  const router = useRouter();
  const [values, setValues] = useState(() => resourceFields(resource));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const change = resourcePatch(resource, values);
  const unchanged = "patch" in change && Object.keys(change.patch).length === 0;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if ("errors" in change) {
      setResult({ ok: false, message: "Check the fields marked.", errors: change.errors });
      return;
    }
    setPending(true);
    const res = await updateResource(workspaceId, resource.id, resource.version, change.patch);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The resource is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The resource wasn't saved"
        message={failed && formMessage(failed, fields)}
        requestId={failed?.requestId}
      />
      <ResourceFieldset
        idPrefix="resource"
        values={values}
        onChange={(next) => setValues((v) => ({ ...v, ...next }))}
        errors={failed?.errors}
        members={members}
      />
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
