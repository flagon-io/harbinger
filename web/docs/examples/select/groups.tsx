"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@harbinger/ui/components/ui/select";

const people = [
  { value: "sam", label: "Sam Rivera" },
  { value: "alex", label: "Alex Chen" },
];
const teams = [
  { value: "ops", label: "Operations" },
  { value: "support", label: "Support" },
];

export default function SelectGroups() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Assign to">
        {(control) => (
          <Select items={[...people, ...teams]} defaultValue="sam">
            <SelectTrigger {...control} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                <SelectLabel>People</SelectLabel>
                {people.map((p) => (
                  <SelectItem key={p.value} value={p.value}>
                    {p.label}
                  </SelectItem>
                ))}
              </SelectGroup>
              <SelectSeparator />
              <SelectGroup>
                <SelectLabel>Teams</SelectLabel>
                {teams.map((t) => (
                  <SelectItem key={t.value} value={t.value}>
                    {t.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        )}
      </FormField>
    </div>
  );
}
