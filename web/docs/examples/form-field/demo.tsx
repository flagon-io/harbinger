"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function FormFieldDemo() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Workspace name" description="Shown to everyone in the workspace, and on invitations.">
        {(control) => <Input {...control} defaultValue="Acme Supply" />}
      </FormField>
    </div>
  );
}
