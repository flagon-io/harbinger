"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

export default function NativeSelectInvalid() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Country" error="Choose a country.">
        {(control) => (
          <NativeSelect {...control} defaultValue="">
            <NativeSelectOption value="" disabled>
              Choose…
            </NativeSelectOption>
            <NativeSelectOption value="CA">Canada</NativeSelectOption>
            <NativeSelectOption value="DE">Germany</NativeSelectOption>
            <NativeSelectOption value="US">United States</NativeSelectOption>
          </NativeSelect>
        )}
      </FormField>
    </div>
  );
}
