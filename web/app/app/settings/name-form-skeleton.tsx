"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// Beside its form, not in it: a loading state that drew it from the form's own module would ship the whole form a
// second time, in the loading state's chunk.

export const description = "Leave it empty to be shown by your email.";

/** The form while your name loads: the same field, its control a skeleton, and its button over the rule. */
export function NameFormSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <FormField label="Name" description={description}>
        {() => <Skeleton className="h-9 w-full sm:max-w-md" />}
      </FormField>
      <div className="flex justify-end border-t pt-4">
        <Skeleton className="h-9 w-24" />
      </div>
    </div>
  );
}
