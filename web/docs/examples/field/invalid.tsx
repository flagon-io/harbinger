import { Field, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

// data-invalid on the field paints its label; aria-invalid on the control paints the control, and is what a screen
// reader hears. FieldError is an alert, read out as it appears.
export default function FieldInvalid() {
  return (
    <Field data-invalid className="max-w-sm">
      <FieldLabel htmlFor="field-invalid-slug">Workspace address</FieldLabel>
      <Input id="field-invalid-slug" defaultValue="acme" aria-invalid aria-describedby="field-invalid-slug-error" />
      <FieldError id="field-invalid-slug-error">That address is taken. Try another.</FieldError>
    </Field>
  );
}
