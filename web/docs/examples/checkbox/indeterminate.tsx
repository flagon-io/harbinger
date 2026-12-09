"use client";

import { useState } from "react";

import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";

const scopes = [
  { name: "records:read", label: "Read records" },
  { name: "records:write", label: "Change records" },
];

// A row choosing all of a group, partly checked while only some are: a token's scopes.
export default function CheckboxIndeterminate() {
  const [chosen, setChosen] = useState(["records:read"]);
  const all = chosen.length === scopes.length;
  return (
    <FieldSet className="w-full max-w-sm">
      <FieldLegend variant="label">Scopes</FieldLegend>
      <FieldGroup className="gap-3">
        <Field orientation="horizontal">
          <Checkbox
            id="scope-records"
            checked={all}
            indeterminate={!all && chosen.length > 0}
            onCheckedChange={(on) => setChosen(on ? scopes.map((s) => s.name) : [])}
          />
          <FieldLabel htmlFor="scope-records">All of records</FieldLabel>
        </Field>
        {scopes.map((s) => (
          <Field key={s.name} orientation="horizontal" className="ps-7">
            <Checkbox
              id={`scope-${s.name}`}
              checked={chosen.includes(s.name)}
              onCheckedChange={(on) => setChosen(on ? [...chosen, s.name] : chosen.filter((n) => n !== s.name))}
            />
            <FieldLabel htmlFor={`scope-${s.name}`} className="font-mono font-normal">
              {s.name}
            </FieldLabel>
          </Field>
        ))}
      </FieldGroup>
    </FieldSet>
  );
}
