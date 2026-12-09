"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

export default function TextareaDefault() {
  return (
    <div className="w-full">
      <FormField label="Note">{(control) => <Textarea {...control} placeholder="Add a note" />}</FormField>
    </div>
  );
}
