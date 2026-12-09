"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@harbinger/ui/components/ui/combobox";

const members = ["Alex Chen", "Morgan Patel", "Sam Rivera"];

export default function ComboboxInvalid() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Reviewer" error="Choose who reviews this record.">
        {(control) => (
          <Combobox items={members}>
            <ComboboxInput {...control} placeholder="Find a member" />
            <ComboboxContent>
              <ComboboxEmpty>No member by that name.</ComboboxEmpty>
              <ComboboxList>
                {(member: string) => (
                  <ComboboxItem key={member} value={member}>
                    {member}
                  </ComboboxItem>
                )}
              </ComboboxList>
            </ComboboxContent>
          </Combobox>
        )}
      </FormField>
    </div>
  );
}
