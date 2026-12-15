"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import type { Role } from "@/lib/roles";

import { type RoleResult, updateRoleDetails } from "../actions";

// A role's name and description, for whoever may manage roles: Save offered once something differs from what's kept.
// Its key is fixed, so it's shown, never edited. They change at once, without publishing: they're what it's called,
// not what it grants.
export function RoleDetailsForm({ workspaceId, role }: { workspaceId: string; role: Role }) {
  const [name, setName] = useState(role.name);
  const [description, setDescription] = useState(role.description ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<RoleResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const unchanged = name.trim() === role.name && description.trim() === (role.description ?? "");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await updateRoleDetails(workspaceId, role.id ?? role.key, role.version, { name, description });
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The role is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The role wasn't saved"
        message={failed && formMessage(failed, ["name", "description"])}
        requestId={failed?.requestId}
      />
      <FormField id="role-name" label="Name" error={errorFor(failed?.errors, "name")}>
        {(control) => (
          <Input
            {...control}
            name="name"
            required
            maxLength={100}
            className="sm:max-w-md"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        )}
      </FormField>
      <FormField id="role-key" label="Key" description="Fixed once it's made: what the API and imports call it.">
        {(control) => (
          <Input {...control} readOnly value={role.key} className="font-mono sm:max-w-md" spellCheck={false} />
        )}
      </FormField>
      <FormField
        id="role-description"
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
            className="sm:max-w-md"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        )}
      </FormField>
      <div className="flex justify-end border-t pt-4">
        <Button type="submit" disabled={pending || unchanged}>
          {pending && <Spinner aria-hidden />}
          Save
        </Button>
      </div>
    </form>
  );
}
