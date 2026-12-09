import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";

export default function CheckboxDisabled() {
  return (
    <Field orientation="horizontal" data-disabled className="w-fit">
      <Checkbox id="checkbox-disabled" disabled defaultChecked />
      <FieldLabel htmlFor="checkbox-disabled">Security emails (always on)</FieldLabel>
    </Field>
  );
}
