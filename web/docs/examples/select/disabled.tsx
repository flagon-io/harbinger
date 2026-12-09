"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@harbinger/ui/components/ui/select";

const roles = [
  { value: "owner", label: "Owner" },
  { value: "member", label: "Member" },
];

// The last owner can't step down: the control is disabled, and the hint says why.
export default function SelectDisabled() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Your role" description="A workspace always has an owner. Make someone else one first.">
        {(control) => (
          <Select items={roles} defaultValue="owner" disabled>
            <SelectTrigger {...control} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {roles.map((r) => (
                <SelectItem key={r.value} value={r.value}>
                  {r.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </FormField>
    </div>
  );
}
