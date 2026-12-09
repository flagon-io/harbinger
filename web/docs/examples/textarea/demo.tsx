"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

export default function TextareaDemo() {
  return (
    <div className="w-full max-w-md">
      <FormField label="Description" description="What this workspace is for. Shown on invitations.">
        {(control) => <Textarea {...control} defaultValue="Orders, contacts and tasks for the Acme Supply team." />}
      </FormField>
    </div>
  );
}
