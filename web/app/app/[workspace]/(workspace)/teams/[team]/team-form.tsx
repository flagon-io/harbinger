"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Team } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";

import { updateTeam } from "../actions";

// The team's name, address and description, in one form: editable by its maintainers and the workspace's owners and
// admins, shown to everyone else, and Save offered once something differs from what's kept. A new address moves the
// page with it.
export function TeamForm({
  slug,
  workspaceId,
  team,
  editable,
}: {
  slug: string;
  workspaceId: string;
  team: Team;
  editable: boolean;
}) {
  const [name, setName] = useState(team.name);
  const [address, setAddress] = useState(team.slug);
  const [description, setDescription] = useState(team.description ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const unchanged =
    name.trim() === team.name && address.trim() === team.slug && description.trim() === (team.description ?? "");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await updateTeam(slug, workspaceId, team, new FormData(event.currentTarget));
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The team is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The team wasn't saved"
        message={failed && formMessage(failed, ["name", "slug", "description"])}
        requestId={failed?.requestId}
      />
      <FormField id="team-name" label="Name" error={errorFor(failed?.errors, "name")}>
        {(control) => (
          <Input
            {...control}
            name="name"
            required
            maxLength={100}
            disabled={!editable}
            className="sm:max-w-md"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        )}
      </FormField>
      <FormField
        id="team-slug"
        label="Address"
        description={`/${slug}/teams/${address.trim() || team.slug}. Unique in the workspace.`}
        error={errorFor(failed?.errors, "slug")}
      >
        {(control) => (
          <Input
            {...control}
            name="slug"
            required
            maxLength={100}
            pattern="[a-z0-9]+(-[a-z0-9]+)*"
            autoCapitalize="none"
            spellCheck={false}
            disabled={!editable}
            className="font-mono sm:max-w-md"
            value={address}
            onChange={(e) => setAddress(e.target.value.toLowerCase())}
          />
        )}
      </FormField>
      <FormField
        id="team-description"
        label="Description"
        description="What it's for, up to 500 characters."
        error={errorFor(failed?.errors, "description")}
      >
        {(control) => (
          <Textarea
            {...control}
            name="description"
            maxLength={500}
            rows={3}
            disabled={!editable}
            className="sm:max-w-md"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        )}
      </FormField>
      {editable && (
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
