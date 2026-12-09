import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SectionHeadingSkeleton, SectionSkeleton, SettingsSkeleton } from "@/app/settings/_settings/settings-header";

// The workspace's General page while it loads: the name and address fields with their button, then the danger zone.
export default function Loading() {
  return (
    <SettingsSkeleton>
      <div className="flex flex-col gap-4">
        <SectionHeadingSkeleton action={false} />
        {[0, 1].map((i) => (
          <div key={i} className="flex flex-col gap-3">
            <Skeleton className="h-3.5 w-16" />
            <Skeleton className="h-9 w-full max-w-md" />
          </div>
        ))}
        <div className="flex justify-end border-t pt-4">
          <Skeleton className="h-9 w-20" />
        </div>
      </div>
      <SectionSkeleton rows={2} />
    </SettingsSkeleton>
  );
}
