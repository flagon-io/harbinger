"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@harbinger/ui/components/ui/select";

const roles = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
  { value: "owner", label: "Owner" },
];

export default function SelectDemo() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Role" description="What they can do in Acme Supply.">
        {(control) => (
          <Select items={roles} defaultValue="member">
            <SelectTrigger {...control} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {roles.map((role) => (
                <SelectItem key={role.value} value={role.value}>
                  {role.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </FormField>
    </div>
  );
}
