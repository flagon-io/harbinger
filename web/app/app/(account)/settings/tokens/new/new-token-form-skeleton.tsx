"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { SkeletonText } from "@harbinger/ui/components/loading";
import { FieldDescription, FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { DEFAULT_EXPIRATION, EXPIRATIONS } from "@/lib/tokens";

// Beside the form, not in it: a loading state that drew it from the form's own module would ship the whole form a
// second time, in the loading state's chunk. The scopes' rows are drawn with the classes ScopeFields takes from here.

export const rowClass = "grid gap-x-6 gap-y-0.5 px-4 py-1.5 sm:grid-cols-[minmax(0,15rem)_1fr]";
export const descriptionClass = (nested: boolean) =>
  nested ? "ps-14 text-sm text-muted-foreground sm:ps-0" : "ps-7 text-sm text-muted-foreground sm:ps-0";

/** What a personal token's scopes are, above them. */
export const SCOPES_DESCRIPTION = "What this token may do as you. Choose only what it needs.";

/**
 * The scopes while the catalog loads: the same legend and line, and the same table, an area's row over each of its
 * scopes', drawn with the rows' own classes. `areas` is how many scopes each area has; a new scope in the catalog
 * adds one here.
 */
export function ScopeFieldsSkeleton({
  areas,
  description = SCOPES_DESCRIPTION,
}: {
  areas: readonly number[];
  description?: string;
}) {
  return (
    <FieldSet>
      <FieldLegend variant="label">Scopes</FieldLegend>
      <FieldDescription>{description}</FieldDescription>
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

/**
 * The form while the scopes load, drawn with the form's own fields and words: its controls and the scopes' rows are
 * skeletons, at their sizes. `areas` is how many scopes each of the catalog's areas has.
 */
export function NewTokenFormSkeleton({ areas }: { areas: readonly number[] }) {
  const expiration = EXPIRATIONS.find((e) => e.value === DEFAULT_EXPIRATION)?.label ?? "";
  return (
    <div className="flex flex-col gap-6">
      <FieldGroup>
        <FormField label="Name" description="What's this token for?">
          {() => <Skeleton className="h-9 w-full sm:max-w-md" />}
        </FormField>
        <FormField label="Expiration" description={`It stops working ${expiration} from now.`}>
          {() => <Skeleton className="h-9 w-full sm:w-72" />}
        </FormField>
        <ScopeFieldsSkeleton areas={areas} />
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Skeleton className="h-9 w-20" />
        <Skeleton className="h-9 w-36" />
      </div>
    </div>
  );
}
