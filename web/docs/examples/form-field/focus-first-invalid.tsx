"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

type Errors = { name?: string; email?: string };

// Submit it empty: the errors appear under their fields, and focus moves to the first one.
export default function FormFieldFocusFirstInvalid() {
  const form = useRef<HTMLFormElement>(null);
  const [errors, setErrors] = useState<Errors>({});
  useFocusFirstInvalid(form, errors);

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    setErrors({
      name: data.get("name") ? undefined : "Enter their name.",
      email: String(data.get("email")).includes("@") ? undefined : "Enter an email address.",
    });
  }

  return (
    <form ref={form} noValidate onSubmit={submit} className="flex w-full max-w-md flex-col gap-6">
      <FieldGroup>
        <FormField label="Name" error={errors.name}>
          {(control) => <Input {...control} name="name" autoComplete="off" />}
        </FormField>
        <FormField label="Email" error={errors.email}>
          {(control) => <Input {...control} name="email" type="email" autoComplete="off" />}
        </FormField>
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Button type="submit">Invite member</Button>
      </div>
    </form>
  );
}
