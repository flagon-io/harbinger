import { Field, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";

// Field lays a field out; the ids that tie its parts together are written by hand here. In a form, FormField does that.
export default function FieldDemo() {
  return (
    <Field className="max-w-sm">
      <FieldLabel htmlFor="field-demo-name">Display name</FieldLabel>
      <Input id="field-demo-name" defaultValue="Sam Rivera" aria-describedby="field-demo-name-hint" />
      <FieldDescription id="field-demo-name-hint">How you appear to others in Acme Supply.</FieldDescription>
    </Field>
  );
}
