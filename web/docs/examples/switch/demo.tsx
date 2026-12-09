import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";

export default function SwitchDemo() {
  return (
    <Field orientation="horizontal" className="w-fit">
      <Switch id="switch-demo" defaultChecked />
      <FieldLabel htmlFor="switch-demo">Email notifications</FieldLabel>
    </Field>
  );
}
