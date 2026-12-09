import { Button } from "@harbinger/ui/components/ui/button";
import { Field, FieldGroup, FieldLabel, FieldSeparator } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function FieldSeparatorExample() {
  return (
    <FieldGroup className="w-full max-w-sm">
      <Field>
        <FieldLabel htmlFor="separator-email">Email</FieldLabel>
        <Input id="separator-email" type="email" placeholder="sam@example.com" />
      </Field>
      <Button>Email me a code</Button>
      <FieldSeparator>or</FieldSeparator>
      <Button variant="outline">Use a passkey</Button>
    </FieldGroup>
  );
}
