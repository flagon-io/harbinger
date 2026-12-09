"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

// The error replaces nothing: the hint stays, and both describe the control.
export default function FormFieldWithError() {
  return (
    <div className="w-full max-w-sm">
      <FormField
        label="Email"
        description="We'll send an invitation to this address."
        error="Enter an email address, like sam@example.com."
      >
        {(control) => <Input {...control} type="email" defaultValue="sam@" />}
      </FormField>
    </div>
  );
}
