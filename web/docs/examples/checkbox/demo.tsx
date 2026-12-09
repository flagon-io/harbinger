import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";

export default function CheckboxDemo() {
  return (
    <Field orientation="horizontal" className="w-fit">
      <Checkbox id="checkbox-demo-terms" />
      <FieldLabel htmlFor="checkbox-demo-terms">I agree to the terms</FieldLabel>
    </Field>
  );
}
