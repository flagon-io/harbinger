"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// Beside its form, not in it: a loading state that drew it from the form's own module would ship the whole form a
// second time, in the loading state's chunk.

export const newPasswordHint =
  "At least 15 characters. A few unrelated words make a strong one; one known from a data breach is refused.";

const control = "h-9 w-full sm:max-w-md";

/** The form while who you are loads: the same fields (the current password's only with one), and its button. */
export function PasswordFormSkeleton({ hasPassword }: { hasPassword: boolean }) {
  return (
    <div className="flex flex-col gap-4">
      <FieldGroup>
        {hasPassword && <FormField label="Current password">{() => <Skeleton className={control} />}</FormField>}
        <FormField label="New password" description={newPasswordHint}>
          {() => <Skeleton className={control} />}
        </FormField>
      </FieldGroup>
      <div className="flex justify-end border-t pt-4">
        <Skeleton className="h-9 w-36" />
      </div>
    </div>
  );
}
