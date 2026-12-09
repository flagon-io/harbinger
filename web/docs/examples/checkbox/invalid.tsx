import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";

export default function CheckboxInvalid() {
  return (
    <Field orientation="horizontal" data-invalid className="max-w-sm">
      <Checkbox id="checkbox-invalid" aria-invalid aria-describedby="checkbox-invalid-error" />
      <FieldContent>
        <FieldLabel htmlFor="checkbox-invalid">I understand every record will be deleted</FieldLabel>
        <FieldError id="checkbox-invalid-error">Confirm this to delete the workspace.</FieldError>
      </FieldContent>
    </Field>
  );
}
