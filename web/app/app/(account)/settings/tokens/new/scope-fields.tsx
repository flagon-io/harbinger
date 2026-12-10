"use client";

import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Label } from "@harbinger/ui/components/ui/label";

import { scopeAreas, type Scope } from "@/lib/tokens";

import { descriptionClass, rowClass, SCOPES_DESCRIPTION } from "./new-token-form-skeleton";

// The scopes a token is granted, as a bordered table grouped by area (the part of a name before its first colon):
// each scope a checkbox with what it allows beside it. An area of more than one scope gets a row of its own choosing
// or clearing all of them, partly checked while only some are; it grants nothing of its own, since no scope implies
// another.
export function ScopeFields({
  scopes,
  chosen,
  onChange,
  error,
  description = SCOPES_DESCRIPTION,
}: {
  scopes: readonly Scope[];
  chosen: readonly string[];
  onChange: (chosen: string[]) => void;
  error?: string;
  /** what the scopes are, above them: a personal token's act as you, a workspace's as the workspace */
  description?: string;
}) {
  const toggle = (names: readonly string[], on: boolean) =>
    onChange(on ? [...new Set([...chosen, ...names])] : chosen.filter((name) => !names.includes(name)));
  return (
    <FieldSet data-invalid={error ? true : undefined}>
      <FieldLegend variant="label">Scopes</FieldLegend>
      <FieldDescription>{description}</FieldDescription>
      <div className="flex flex-col divide-y rounded-lg border">
        {scopeAreas(scopes).map(({ area, scopes: inArea }) => {
          const names = inArea.map((s) => s.name);
          const picked = names.filter((name) => chosen.includes(name)).length;
          const several = inArea.length > 1;
          return (
            <div key={area} role="group" aria-label={`${area} scopes`} className="py-1.5">
              {several && (
                <ScopeRow
                  id={`scope-${area}`}
                  label={area}
                  srLabel={`All ${area} scopes`}
                  description={`Every ${area} scope below.`}
                  checked={picked === names.length}
                  indeterminate={picked > 0 && picked < names.length}
                  onChange={(on) => toggle(names, on)}
                  invalid={Boolean(error)}
                  strong
                />
              )}
              {inArea.map((scope) => (
                <ScopeRow
                  key={scope.name}
                  id={`scope-${scope.name.replaceAll(":", "-")}`}
                  label={scope.name}
                  description={scope.description}
                  checked={chosen.includes(scope.name)}
                  onChange={(on) => toggle([scope.name], on)}
                  invalid={Boolean(error)}
                  nested={several}
                  strong={!several}
                />
              ))}
            </div>
          );
        })}
      </div>
      <FieldError>{error}</FieldError>
    </FieldSet>
  );
}

function ScopeRow({
  id,
  label,
  srLabel,
  description,
  checked,
  indeterminate = false,
  onChange,
  invalid,
  nested = false,
  strong = false,
}: {
  id: string;
  label: string;
  /** the checkbox's name, when the visible label alone wouldn't say what it does */
  srLabel?: string;
  description: string;
  checked: boolean;
  indeterminate?: boolean;
  onChange: (on: boolean) => void;
  invalid: boolean;
  nested?: boolean;
  strong?: boolean;
}) {
  return (
    <div className={rowClass}>
      <div className={nested ? "flex min-w-0 items-center gap-3 ps-7" : "flex min-w-0 items-center gap-3"}>
        <Checkbox
          id={id}
          checked={checked}
          indeterminate={indeterminate}
          aria-invalid={invalid || undefined}
          aria-describedby={`${id}-description`}
          onCheckedChange={(on) => onChange(on)}
        />
        <Label htmlFor={id} className={strong ? "font-mono text-sm font-semibold" : "font-mono text-sm font-normal"}>
          {srLabel ? (
            <>
              <span className="sr-only">{srLabel}</span>
              <span aria-hidden>{label}</span>
            </>
          ) : (
            label
          )}
        </Label>
      </div>
      <p id={`${id}-description`} className={descriptionClass(nested)}>
        {description}
      </p>
    </div>
  );
}
