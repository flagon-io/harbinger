import { ChevronRightIcon } from "lucide-react";

import type { Field } from "@/lib/reference/operations";

import { Inline } from "./inline";

// A list of fields: each one's name, type and whether it's required, what it is, and its limits where its
// description doesn't already give them. An object's own fields fold away beneath it.
export function Fields({ fields }: { fields: Field[] }) {
  return (
    <ul className="divide-y border-y">
      {fields.map((field) => (
        <li key={field.name} className="py-4">
          <FieldItem field={field} />
        </li>
      ))}
    </ul>
  );
}

function FieldItem({ field }: { field: Field }) {
  const location = field.rules[0]?.startsWith("in the ") ? field.rules[0] : undefined;
  const limits = field.rules.filter((r) => r !== location);
  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <code className="font-mono font-semibold text-foreground">{field.name}</code>
        <span className="text-muted-foreground">{field.type}</span>
        {location && <span className="text-muted-foreground">{location}</span>}
        {field.required && <span className="font-medium text-foreground">required</span>}
      </p>
      {field.description && (
        <p className="text-muted-foreground">
          <Inline text={field.description} />
        </p>
      )}
      {!field.description && limits.length > 0 && (
        <p className="text-muted-foreground">{limits.map(capitalize).join(". ")}.</p>
      )}
      {field.children.length > 0 && (
        <details className="group mt-2 rounded-lg border">
          <summary className="flex list-none items-center gap-1.5 px-3 py-2 font-medium text-muted-foreground hover:text-foreground [&::-webkit-details-marker]:hidden">
            <ChevronRightIcon className="size-4 transition-transform group-open:rotate-90" />
            Its {field.children.length} {field.children.length === 1 ? "field" : "fields"}
          </summary>
          <div className="border-t px-3">
            <ul className="divide-y">
              {field.children.map((child) => (
                <li key={child.name} className="py-3">
                  <FieldItem field={child} />
                </li>
              ))}
            </ul>
          </div>
        </details>
      )}
    </div>
  );
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}
