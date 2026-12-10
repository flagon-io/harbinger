"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ScopeFieldsSkeleton } from "@/app/(account)/settings/tokens/new/new-token-form-skeleton";
import {
  DEFAULT_WORKSPACE_TOKEN_EXPIRATION,
  WORKSPACE_SCOPES_DESCRIPTION,
  WORKSPACE_TOKEN_EXPIRATIONS,
} from "@/lib/workspace-tokens";

// Beside the form, not in it, as a personal token's is: the form while the scopes load, drawn with its own fields and
// words, its controls and the scopes' rows skeletons at their sizes. `areas` is how many scopes each area has.
export function NewAccessTokenFormSkeleton({ areas }: { areas: readonly number[] }) {
  const expiration = WORKSPACE_TOKEN_EXPIRATIONS.find((e) => e.value === DEFAULT_WORKSPACE_TOKEN_EXPIRATION)?.label;
  return (
    <div className="flex flex-col gap-6">
      <FieldGroup>
        <FormField label="Name" description="What's this token for?">
          {() => <Skeleton className="h-9 w-full sm:max-w-md" />}
        </FormField>
        <FormField label="Expiration" description={`It stops working ${expiration ?? ""} from now.`}>
          {() => <Skeleton className="h-9 w-full sm:w-72" />}
        </FormField>
        <ScopeFieldsSkeleton areas={areas} description={WORKSPACE_SCOPES_DESCRIPTION} />
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Skeleton className="h-9 w-20" />
        <Skeleton className="h-9 w-36" />
      </div>
    </div>
  );
}
