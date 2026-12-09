"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function InputDisabled() {
  return (
    <div className="w-full">
      <FormField label="Workspace ID" description="Set when the workspace was made.">
        {(control) => <Input {...control} disabled defaultValue="0193a5c2-7f1e" />}
      </FormField>
    </div>
  );
}
