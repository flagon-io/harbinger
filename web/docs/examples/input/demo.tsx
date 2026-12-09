"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function InputDemo() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Email">
        {(control) => <Input {...control} type="email" placeholder="sam@example.com" />}
      </FormField>
    </div>
  );
}
