import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SectionHeadingSkeleton, SectionSkeleton, SettingsSkeleton } from "../_settings/settings-header";

// Password and security while it loads: the password's section (two fields and its button), then what's to come.
export default function Loading() {
  return (
    <SettingsSkeleton>
      <div className="flex flex-col gap-4">
        <SectionHeadingSkeleton action />
        {[0, 1].map((i) => (
          <div key={i} className="flex flex-col gap-3">
            <Skeleton className="h-3.5 w-32" />
            <Skeleton className="h-9 w-full max-w-md" />
          </div>
        ))}
        <div className="flex justify-end border-t pt-4">
          <Skeleton className="h-9 w-36" />
        </div>
      </div>
      <SectionSkeleton rows={2} />
    </SettingsSkeleton>
  );
}
