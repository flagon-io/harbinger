"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function InputDefault() {
  return (
    <div className="w-full">
      <FormField label="Record name">{(control) => <Input {...control} defaultValue="Quarterly review" />}</FormField>
    </div>
  );
}
