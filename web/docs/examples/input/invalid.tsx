"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function InputInvalid() {
  return (
    <div className="w-full">
      <FormField label="Workspace address" error="That address is taken.">
        {(control) => <Input {...control} defaultValue="acme" />}
      </FormField>
    </div>
  );
}
