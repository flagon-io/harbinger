import {
  Field,
  FieldContent,
  FieldDescription,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";

const layouts = [
  { value: "list", label: "List", hint: "One record a row." },
  { value: "board", label: "Board", hint: "Columns by status." },
];

// The whole card is the label, so it's all clickable; the radio inside keeps the keyboard and the state.
export default function RadioGroupCards() {
  return (
    <FieldSet className="w-full max-w-md">
      <FieldLegend variant="label">Default layout</FieldLegend>
      <RadioGroup defaultValue="list" className="grid gap-3 sm:grid-cols-2">
        {layouts.map((l) => (
          <FieldLabel key={l.value} htmlFor={`layout-${l.value}`}>
            <Field orientation="horizontal">
              <RadioGroupItem id={`layout-${l.value}`} value={l.value} />
              <FieldContent>
                <span className="font-medium">{l.label}</span>
                <FieldDescription>{l.hint}</FieldDescription>
              </FieldContent>
            </Field>
          </FieldLabel>
        ))}
      </RadioGroup>
    </FieldSet>
  );
}
