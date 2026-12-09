import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";

// The description beside the label, tied to the checkbox, so it's read when the checkbox is focused.
export default function CheckboxWithDescription() {
  return (
    <Field orientation="horizontal" className="max-w-sm">
      <Checkbox id="checkbox-public" aria-describedby="checkbox-public-hint" defaultChecked />
      <FieldContent>
        <FieldLabel htmlFor="checkbox-public">Anyone with an invitation link can join</FieldLabel>
        <FieldDescription id="checkbox-public-hint">They join as members; you can remove them later.</FieldDescription>
      </FieldContent>
    </Field>
  );
}
