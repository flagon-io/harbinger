"use client";

import { SkeletonText } from "@harbinger/ui/components/loading";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Label } from "@harbinger/ui/components/ui/label";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { scopeAreas, type Scope } from "@/lib/tokens";

// The scopes a token is granted, as a bordered table grouped by area (the part of a name before its first colon):
// each scope a checkbox with what it allows beside it. An area of more than one scope gets a row of its own choosing
// or clearing all of them, partly checked while only some are; it grants nothing of its own, since no scope implies
// another.
export function ScopeFields({
  scopes,
  chosen,
  onChange,
  error,
}: {
  scopes: readonly Scope[];
  chosen: readonly string[];
  onChange: (chosen: string[]) => void;
  error?: string;
}) {
  const toggle = (names: readonly string[], on: boolean) =>
    onChange(on ? [...new Set([...chosen, ...names])] : chosen.filter((name) => !names.includes(name)));
  return (
    <FieldSet data-invalid={error ? true : undefined}>
      <FieldLegend variant="label">Scopes</FieldLegend>
      <FieldDescription>What this token may do as you. Choose only what it needs.</FieldDescription>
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

const rowClass = "grid gap-x-6 gap-y-0.5 px-4 py-1.5 sm:grid-cols-[minmax(0,15rem)_1fr]";
const descriptionClass = (nested: boolean) =>
  nested ? "ps-14 text-sm text-muted-foreground sm:ps-0" : "ps-7 text-sm text-muted-foreground sm:ps-0";

/**
 * The scopes while the catalog loads: the same legend and line, and the same table, an area's row over each of its
 * scopes', drawn with the rows' own classes. `areas` is how many scopes each area has; a new scope in the catalog
 * adds one here.
 */
export function ScopeFieldsSkeleton({ areas }: { areas: readonly number[] }) {
  return (
    <FieldSet>
      <FieldLegend variant="label">Scopes</FieldLegend>
      <FieldDescription>What this token may do as you. Choose only what it needs.</FieldDescription>
      <div className="flex flex-col divide-y rounded-lg border">
        {areas.map((count, area) => (
          <div key={area} className="py-1.5">
            {Array.from({ length: count > 1 ? count + 1 : 1 }, (_, i) => {
              const nested = count > 1 && i > 0;
              return (
                <div key={i} className={rowClass}>
                  <div className={nested ? "flex min-w-0 items-center gap-3 ps-7" : "flex min-w-0 items-center gap-3"}>
                    <Skeleton className="size-4 shrink-0 rounded-sm" />
                    <SkeletonText className="w-28 font-mono text-sm" />
                  </div>
                  <span className={`block ${descriptionClass(nested)}`}>
                    <SkeletonText className="w-64" />
                    {/* A scope's line takes two on a phone, under its name. */}
                    {nested && <SkeletonText className="w-32 sm:hidden" />}
                  </span>
                </div>
              );
            })}
          </div>
        ))}
      </div>
    </FieldSet>
  );
}
