"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// Beside its form, not in it: a loading state that drew it from the form's own module would ship the whole form a
// second time, in the loading state's chunk.

/**
 * The form while the workspace loads: the same two fields in their words, their controls skeletons, the address's
 * hint (which starts with the address itself) as its lines, two on a wide screen and three on a phone, and Save over
 * its rule, as an owner or admin sees it.
 */
export function WorkspaceFormSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <FormField label="Name">{() => <Skeleton className="h-9 w-full sm:max-w-md" />}</FormField>
      <FormField
        label="Address"
        description={
          <>
            <SkeletonText className="w-full" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-1/3" />
          </>
        }
      >
        {() => <Skeleton className="h-9 w-full sm:max-w-md" />}
      </FormField>
      <div className="flex justify-end border-t pt-4">
        <Skeleton className="h-9 w-16" />
      </div>
    </div>
  );
}
