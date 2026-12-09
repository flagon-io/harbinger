import { Field, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";

const roles = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
  { value: "owner", label: "Owner" },
];

export default function RadioGroupDemo() {
  return (
    <FieldSet className="w-fit">
      <FieldLegend variant="label">Role</FieldLegend>
      <RadioGroup defaultValue="member">
        {roles.map((r) => (
          <Field key={r.value} orientation="horizontal">
            <RadioGroupItem id={`role-${r.value}`} value={r.value} />
            <FieldLabel htmlFor={`role-${r.value}`}>{r.label}</FieldLabel>
          </Field>
        ))}
      </RadioGroup>
    </FieldSet>
  );
}
