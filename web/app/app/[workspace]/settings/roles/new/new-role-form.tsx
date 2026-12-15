"use client";

import Link from "next/link";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import { errorFor, formMessage } from "@/lib/forms";
import { RESERVED_ROLE_KEYS, roleKeyFrom } from "@/lib/roles";

import { createRole } from "../actions";

const FIELDS = ["name", "key", "description", "from", "grants"];

// A new role: its name, its key (made from the name until it's typed, fixed once made), what it's for, and where its
// draft starts. Least privilege by default: it starts with nothing, unless another role is chosen to copy. Made with
// an Idempotency-Key, after confirming it's you when the API asks; then on to its page, to choose what it grants.
export function NewRoleForm({
  slug,
  workspaceId,
  from,
}: {
  slug: string;
  workspaceId: string;
  /** the roles a new one may start from: the built-in ones and the workspace's own, published */
  from: readonly { key: string; name: string }[];
}) {
  const stepUp = useStepUp();
  const [name, setName] = useState("");
  const [key, setKey] = useState("");
  const [keyTyped, setKeyTyped] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const keys = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const shownKey = keyTyped ? key : roleKeyFrom(name);
  const reserved = RESERVED_ROLE_KEYS.has(shownKey) ? "is kept for a built-in role: choose another" : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const input = {
      name: String(data.get("name") ?? ""),
      key: String(data.get("key") ?? ""),
      description: String(data.get("description") ?? ""),
      from: String(data.get("from") ?? ""),
    };
    // One key while what's sent is the same, so a retry is the same role; a new one once confirmed, a new operation.
    const body = JSON.stringify(input);
    if (keys.current?.body !== body) {
      keys.current = { body, key: crypto.randomUUID() };
    }
    const first = keys.current.key;
    setPending(true);
    const res = await stepUp((attempt) =>
      createRole(slug, workspaceId, input, attempt === 0 ? first : crypto.randomUUID()),
    );
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The role wasn't made"
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldGroup>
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
        <FormField
          id="role-key"
          label="Key"
          description="What the API and imports call it: lowercase words joined by hyphens. Fixed once it's made."
          error={reserved ?? errorFor(failed?.errors, "key")}
        >
          {(control) => (
            <Input
              {...control}
              name="key"
              required
              maxLength={40}
              pattern="[a-z][a-z0-9]*(-[a-z0-9]+)*"
              autoCapitalize="none"
              spellCheck={false}
              className="font-mono sm:max-w-md"
              value={shownKey}
              onChange={(e) => {
                setKeyTyped(true);
                setKey(e.target.value.toLowerCase());
              }}
            />
          )}
        </FormField>
        <FormField
          id="role-description"
          label="Description"
          description="What it's for, up to 500 characters."
          error={errorFor(failed?.errors, "description")}
        >
          {(control) => <Textarea {...control} name="description" maxLength={500} rows={3} className="sm:max-w-md" />}
        </FormField>
        <FormField
          id="role-from"
          label="Start from"
          description="Its draft grants this to begin with. You choose the rest on its page, before publishing it."
          error={errorFor(failed?.errors, "from")}
        >
          {(control) => (
            <NativeSelect {...control} name="from" defaultValue="" className="w-full sm:max-w-md">
              <NativeSelectOption value="">Nothing</NativeSelectOption>
              {from.map((r) => (
                <NativeSelectOption key={r.key} value={r.key}>
                  What {r.name} grants
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Link href={`/${slug}/settings/roles`} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending || Boolean(reserved)}>
          {pending && <Spinner aria-hidden />}
          Make role
        </Button>
      </div>
    </form>
  );
}
