import {
  Field,
  FieldContent,
  FieldDescription,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";

const visibility = [
  { value: "workspace", label: "Everyone in the workspace", hint: "Every member can find and open it." },
  { value: "team", label: "My team", hint: "Only the members of Operations." },
  { value: "private", label: "Only me", hint: "Nobody else sees it until you share it." },
];

export default function RadioGroupWithDescriptions() {
  return (
    <FieldSet className="w-full max-w-sm">
      <FieldLegend variant="label">Who can see this record</FieldLegend>
      <RadioGroup defaultValue="workspace">
        {visibility.map((v) => (
          <Field key={v.value} orientation="horizontal">
            <RadioGroupItem
              id={`visibility-${v.value}`}
              value={v.value}
              aria-describedby={`visibility-${v.value}-hint`}
            />
            <FieldContent>
              <FieldLabel htmlFor={`visibility-${v.value}`}>{v.label}</FieldLabel>
              <FieldDescription id={`visibility-${v.value}-hint`}>{v.hint}</FieldDescription>
            </FieldContent>
          </Field>
        ))}
      </RadioGroup>
    </FieldSet>
  );
}
