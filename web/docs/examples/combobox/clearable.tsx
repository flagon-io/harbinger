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

const contacts = ["Avery Stone", "Casey Morgan", "Drew Ellis", "Jamie Fox"];

// showClear swaps the trigger for a button that empties it, once there's a value.
export default function ComboboxClearable() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Primary contact">
        {(control) => (
          <Combobox items={contacts} defaultValue="Casey Morgan">
            <ComboboxInput {...control} showClear placeholder="Find a contact" />
            <ComboboxContent>
              <ComboboxEmpty>No contact by that name.</ComboboxEmpty>
              <ComboboxList>
                {(contact: string) => (
                  <ComboboxItem key={contact} value={contact}>
                    {contact}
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
