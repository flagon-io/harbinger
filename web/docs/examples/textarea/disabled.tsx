"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

export default function TextareaDisabled() {
  return (
    <div className="w-full">
      <FormField label="Note">
        {(control) => <Textarea {...control} disabled defaultValue="Locked while it's reviewed." />}
      </FormField>
    </div>
  );
}
