import { Field, FieldError, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";

export default function RadioGroupInvalid() {
  return (
    <FieldSet data-invalid className="w-fit">
      <FieldLegend variant="label">When the trial ends</FieldLegend>
      <RadioGroup aria-invalid aria-describedby="trial-error">
        <Field orientation="horizontal">
          <RadioGroupItem id="trial-keep" value="keep" aria-invalid />
          <FieldLabel htmlFor="trial-keep">Keep the workspace</FieldLabel>
        </Field>
        <Field orientation="horizontal">
          <RadioGroupItem id="trial-close" value="close" aria-invalid />
          <FieldLabel htmlFor="trial-close">Close it</FieldLabel>
        </Field>
      </RadioGroup>
      <FieldError id="trial-error">Choose what happens when the trial ends.</FieldError>
    </FieldSet>
  );
}
