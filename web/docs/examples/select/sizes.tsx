"use client";

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@harbinger/ui/components/ui/select";

const sorts = [
  { value: "updated", label: "Last updated" },
  { value: "name", label: "Name" },
];

// The small size sits in a toolbar, beside small buttons. A toolbar's select is named by aria-label.
export default function SelectSizes() {
  return (
    <div className="flex flex-wrap items-center gap-3">
      {(["sm", "default"] as const).map((size) => (
        <Select key={size} items={sorts} defaultValue="updated">
          <SelectTrigger size={size} aria-label={`Sort by (${size})`} className="w-40">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {sorts.map((s) => (
              <SelectItem key={s.value} value={s.value}>
                {s.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ))}
    </div>
  );
}
