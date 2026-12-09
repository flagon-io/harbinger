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

const members = ["Alex Chen", "Jordan Lee", "Morgan Patel", "Riley Brooks", "Sam Rivera", "Taylor Kim"];

// Choosing one of many by typing: the record's owner, from the workspace's members.
export default function ComboboxDemo() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Owner">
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
