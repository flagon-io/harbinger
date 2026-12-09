"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

export default function TextareaInvalid() {
  return (
    <div className="w-full">
      <FormField label="Reason" error="Say why, so the others know.">
        {(control) => <Textarea {...control} />}
      </FormField>
    </div>
  );
}
