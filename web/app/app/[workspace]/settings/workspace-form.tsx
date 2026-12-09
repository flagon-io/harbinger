"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Workspace } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { can } from "@/lib/workspaces";

import { updateWorkspace } from "./actions";

// The workspace's name and slug, in one form: each field editable only by a role the API lets change it (a disabled
// one isn't sent), and Save offered once something differs from what's kept. A new slug moves the page with it.
export function WorkspaceForm({ workspace }: { workspace: Workspace }) {
  const [name, setName] = useState(workspace.name);
  const [slug, setSlug] = useState(workspace.slug);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const renames = can(workspace.role, "rename");
  const moves = can(workspace.role, "administer");
  const unchanged = name.trim() === workspace.name && slug.trim() === workspace.slug;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await updateWorkspace(workspace.id, workspace.slug, new FormData(event.currentTarget));
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The workspace is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The workspace wasn't saved"
        message={failed && formMessage(failed, ["name", "slug"])}
        requestId={failed?.requestId}
      />
      <FormField id="workspace-name" label="Name" error={errorFor(failed?.errors, "name")}>
        {(control) => (
          <Input
            {...control}
            name="name"
            required
            maxLength={100}
            disabled={!renames}
            className="sm:max-w-md"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        )}
      </FormField>
      <FormField
        id="workspace-slug"
        label="Address"
        description={`/${slug.trim() || workspace.slug}. If it changes, the old address takes its members here for 90 days, and no other workspace may take it meanwhile.`}
        error={errorFor(failed?.errors, "slug")}
      >
        {(control) => (
          <Input
            {...control}
            name="slug"
            required
            minLength={3}
            maxLength={40}
            pattern="[a-z0-9][a-z0-9\-]*[a-z0-9]"
            autoCapitalize="none"
            spellCheck={false}
            disabled={!moves}
            className="font-mono sm:max-w-md"
            value={slug}
            onChange={(e) => setSlug(e.target.value.toLowerCase())}
          />
        )}
      </FormField>
      {(renames || moves) && (
        <div className="flex justify-end border-t pt-4">
          <Button type="submit" disabled={pending || unchanged}>
            {pending && <Spinner aria-hidden />}
            Save
          </Button>
        </div>
      )}
    </form>
  );
}
