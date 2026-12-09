"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

// The type that matches the value, and its autocomplete: the right keyboard on a phone, and the browser fills it in.
export default function InputTypes() {
  return (
    <FieldGroup className="w-full max-w-sm">
      <FormField label="Email">
        {(control) => <Input {...control} type="email" autoComplete="email" placeholder="sam@example.com" />}
      </FormField>
      <FormField label="Password">
        {(control) => <Input {...control} type="password" autoComplete="new-password" />}
      </FormField>
      <FormField label="Seats">{(control) => <Input {...control} type="number" min={1} defaultValue={5} />}</FormField>
      <FormField label="Phone">{(control) => <Input {...control} type="tel" autoComplete="tel" />}</FormField>
    </FieldGroup>
  );
}
