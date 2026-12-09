"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@harbinger/ui/components/ui/select";

const expirations = [
  { value: "30", label: "30 days" },
  { value: "90", label: "90 days" },
  { value: "365", label: "A year" },
];

export default function SelectInvalid() {
  return (
    <div className="w-full max-w-sm">
      <FormField label="Expiration" error="Choose when the token expires.">
        {(control) => (
          <Select items={expirations}>
            <SelectTrigger {...control} className="w-full">
              <SelectValue placeholder="Choose…" />
            </SelectTrigger>
            <SelectContent>
              {expirations.map((e) => (
                <SelectItem key={e.value} value={e.value}>
                  {e.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </FormField>
    </div>
  );
}
