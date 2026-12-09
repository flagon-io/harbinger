import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";

export default function FieldHorizontal() {
  return (
    <Field orientation="horizontal">
      <Switch id="field-horizontal-digest" defaultChecked />
      <FieldLabel htmlFor="field-horizontal-digest">Weekly digest</FieldLabel>
    </Field>
  );
}
