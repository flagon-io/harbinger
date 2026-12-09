"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { NativeSelect, NativeSelectOptGroup, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

export default function NativeSelectGroups() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Status">
        {(control) => (
          <NativeSelect {...control} defaultValue="in-progress">
            <NativeSelectOptGroup label="Open">
              <NativeSelectOption value="new">New</NativeSelectOption>
              <NativeSelectOption value="in-progress">In progress</NativeSelectOption>
            </NativeSelectOptGroup>
            <NativeSelectOptGroup label="Closed">
              <NativeSelectOption value="done">Done</NativeSelectOption>
              <NativeSelectOption value="cancelled">Cancelled</NativeSelectOption>
            </NativeSelectOptGroup>
          </NativeSelect>
        )}
      </FormField>
    </div>
  );
}
