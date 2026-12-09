import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function FieldVertical() {
  return (
    <Field>
      <FieldLabel htmlFor="field-vertical-email">Email</FieldLabel>
      <Input id="field-vertical-email" type="email" placeholder="sam@example.com" />
    </Field>
  );
}
