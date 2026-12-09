import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SectionHeadingSkeleton, SettingsSkeleton } from "./_settings/settings-header";

// Your profile while it loads: the picture beside its buttons, the name's field and its button, and the email.
export default function Loading() {
  return (
    <SettingsSkeleton>
      <div className="flex flex-col gap-4">
        <SectionHeadingSkeleton action={false} />
        <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
          <Skeleton className="size-24 rounded-full" />
          <div className="flex flex-col gap-2">
            <Skeleton className="h-8 w-40" />
            <div className="flex h-5 items-center">
              <Skeleton className="h-3.5 w-64" />
            </div>
          </div>
        </div>
      </div>
      <div className="flex flex-col gap-4">
        <SectionHeadingSkeleton action={false} />
        <div className="flex flex-col gap-3">
          <Skeleton className="h-3.5 w-12" />
          <Skeleton className="h-9 w-full max-w-md" />
          <Skeleton className="h-3.5 w-64" />
        </div>
        <div className="flex justify-end border-t pt-4">
          <Skeleton className="h-9 w-28" />
        </div>
      </div>
      <div className="flex flex-col gap-4">
        <SectionHeadingSkeleton action />
        <Skeleton className="h-11.5 w-full rounded-lg" />
      </div>
    </SettingsSkeleton>
  );
}
