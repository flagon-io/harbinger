import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";

// Related controls under one legend: the fieldset names the group, each label its own control.
export default function FieldFieldset() {
  return (
    <FieldSet className="w-full max-w-sm">
      <FieldLegend>Notify me about</FieldLegend>
      <FieldDescription>Sent to the address on your account.</FieldDescription>
      <FieldGroup className="gap-3">
        <Field orientation="horizontal">
          <Checkbox id="fieldset-mentions" defaultChecked />
          <FieldLabel htmlFor="fieldset-mentions">Mentions</FieldLabel>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id="fieldset-assigned" defaultChecked />
          <FieldLabel htmlFor="fieldset-assigned">Records assigned to me</FieldLabel>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id="fieldset-invites" />
          <FieldLabel htmlFor="fieldset-invites">New members joining</FieldLabel>
        </Field>
      </FieldGroup>
    </FieldSet>
  );
}
