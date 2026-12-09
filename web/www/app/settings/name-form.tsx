"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { errorFor, formMessage } from "@/lib/forms";

import type { ActionResult } from "./_settings/action-result";
import { FailedAlert } from "./_settings/failed-alert";
import { updateName } from "./profile-actions";

// Your name, as people in your workspaces see it: saved when you say so, and said in a toast. Left empty, you're
// shown by your email instead. Save is offered only once it differs from what's kept.
export function NameForm({ name }: { name: string | null }) {
  const [value, setValue] = useState(name ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const unchanged = value.trim() === (name ?? "");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await updateName(new FormData(event.currentTarget));
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "Your name is saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="Your name wasn't saved"
        message={failed && formMessage(failed, ["name"])}
        requestId={failed?.requestId}
      />
      <FormField
        id="profile-name"
        label="Name"
        description="Leave it empty to be shown by your email."
        error={errorFor(failed?.errors, "name")}
      >
        {(control) => (
          <Input
            {...control}
            name="name"
            autoComplete="name"
            maxLength={100}
            className="sm:max-w-md"
            value={value}
            onChange={(e) => setValue(e.target.value)}
          />
        )}
      </FormField>
      <div className="flex justify-end border-t pt-4">
        <Button type="submit" disabled={pending || unchanged}>
          {pending && <Spinner aria-hidden />}
          Save name
        </Button>
      </div>
    </form>
  );
}
