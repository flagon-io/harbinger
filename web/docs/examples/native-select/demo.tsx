"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

export default function NativeSelectDemo() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Time zone">
        {(control) => (
          <NativeSelect {...control} defaultValue="UTC">
            <NativeSelectOption value="America/New_York">New York (UTC−5)</NativeSelectOption>
            <NativeSelectOption value="UTC">UTC</NativeSelectOption>
            <NativeSelectOption value="Europe/Berlin">Berlin (UTC+1)</NativeSelectOption>
            <NativeSelectOption value="Asia/Tokyo">Tokyo (UTC+9)</NativeSelectOption>
          </NativeSelect>
        )}
      </FormField>
    </div>
  );
}
