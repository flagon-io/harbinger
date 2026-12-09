"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from "@harbinger/ui/components/ui/input-group";

// Text before and after the value: what it's a part of. The addons are read out with the field's hint, not its name.
export default function InputGroupInlineAddons() {
  return (
    <div className="w-full max-w-md">
      <FormField label="Workspace address" description="Letters, numbers and dashes.">
        {(control) => (
          <InputGroup>
            <InputGroupInput {...control} defaultValue="acme-supply" />
            <InputGroupAddon>
              <InputGroupText>https://</InputGroupText>
            </InputGroupAddon>
            <InputGroupAddon align="inline-end">
              <InputGroupText>.example.com</InputGroupText>
            </InputGroupAddon>
          </InputGroup>
        )}
      </FormField>
    </div>
  );
}
