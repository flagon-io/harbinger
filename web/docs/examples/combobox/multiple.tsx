"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
  ComboboxValue,
  useComboboxAnchor,
} from "@harbinger/ui/components/ui/combobox";

const labels = ["Follow up", "Priority", "Waiting", "New", "Archived later"];

// Several at once, each a chip. The popup is anchored to the whole box, not the input inside it.
export default function ComboboxMultiple() {
  const anchor = useComboboxAnchor();
  return (
    <div className="w-full max-w-sm">
      <FormField label="Labels">
        {(control) => (
          <Combobox multiple items={labels} defaultValue={["Priority"]}>
            <ComboboxChips ref={anchor}>
              <ComboboxValue>
                {(values: string[]) => (
                  <>
                    {values.map((value) => (
                      <ComboboxChip key={value}>{value}</ComboboxChip>
                    ))}
                    <ComboboxChipsInput {...control} placeholder={values.length ? "" : "Add a label"} />
                  </>
                )}
              </ComboboxValue>
            </ComboboxChips>
            <ComboboxContent anchor={anchor}>
              <ComboboxEmpty>No label by that name.</ComboboxEmpty>
              <ComboboxList>
                {(label: string) => (
                  <ComboboxItem key={label} value={label}>
                    {label}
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
