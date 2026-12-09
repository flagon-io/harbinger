import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";

export default function SwitchDisabled() {
  return (
    <Field orientation="horizontal" data-disabled className="max-w-sm">
      <Switch id="switch-disabled" disabled aria-describedby="switch-disabled-hint" />
      <FieldContent>
        <FieldLabel htmlFor="switch-disabled">Single sign-on</FieldLabel>
        <FieldDescription id="switch-disabled-hint">Only the workspace&apos;s owner can turn this on.</FieldDescription>
      </FieldContent>
    </Field>
  );
}
