import { Field, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";

export default function SwitchSizes() {
  return (
    <div className="flex flex-col gap-3">
      <Field orientation="horizontal" className="w-fit">
        <Switch id="switch-size-sm" size="sm" defaultChecked />
        <FieldLabel htmlFor="switch-size-sm">Small</FieldLabel>
      </Field>
      <Field orientation="horizontal" className="w-fit">
        <Switch id="switch-size-default" defaultChecked />
        <FieldLabel htmlFor="switch-size-default">Default</FieldLabel>
      </Field>
    </div>
  );
}
