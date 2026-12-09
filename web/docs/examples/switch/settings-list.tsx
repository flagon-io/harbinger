"use client";

import { useState } from "react";

import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Switch } from "@harbinger/ui/components/ui/switch";

const settings = [
  { id: "mentions", label: "Mentions", hint: "When someone mentions you in a note." },
  { id: "assigned", label: "Assignments", hint: "When a record is assigned to you." },
  { id: "digest", label: "Weekly digest", hint: "What changed in Acme Supply, on Mondays." },
];

// A preference that applies at once, a row each: the label and its hint at the start, the switch at the end.
export default function SwitchSettingsList() {
  const [on, setOn] = useState<Record<string, boolean>>({ mentions: true, assigned: true, digest: false });
  return (
    <div className="flex w-full max-w-lg flex-col divide-y rounded-lg border">
      {settings.map((s) => (
        <Field key={s.id} orientation="horizontal" className="px-4 py-3">
          <FieldContent>
            <FieldLabel htmlFor={`setting-${s.id}`}>{s.label}</FieldLabel>
            <FieldDescription id={`setting-${s.id}-hint`}>{s.hint}</FieldDescription>
          </FieldContent>
          <Switch
            id={`setting-${s.id}`}
            aria-describedby={`setting-${s.id}-hint`}
            checked={on[s.id]}
            onCheckedChange={(checked) => setOn({ ...on, [s.id]: checked })}
          />
        </Field>
      ))}
    </div>
  );
}
