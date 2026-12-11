import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { stopsSection } from "./my-day-sections";

// The day while it loads, or while the browser says which zone it's in: the day's line and its buttons, then the
// stops' section in its words with two stops' cards, each its number, its lines and its buttons, at their sizes.
export function StopsLoading() {
  return (
    <div className="flex flex-col gap-10">
      <div className="flex flex-col gap-3">
        <SkeletonText className="w-64" />
        <div className="flex flex-wrap gap-2">
          <Skeleton className="h-8 w-32" />
          <Skeleton className="h-8 w-28" />
          <Skeleton className="h-8 w-48" />
        </div>
      </div>
      <SettingsSection {...stopsSection} description={<SkeletonText className="w-32" />}>
        <div className="flex flex-col gap-4">
          {[0, 1].map((i) => (
            <div key={i} className="flex flex-col gap-4 rounded-lg border p-4">
              <div className="flex items-start gap-3">
                <Skeleton className="size-8 rounded-full" />
                <div className="flex flex-1 flex-col gap-2">
                  <SkeletonText className="w-48 text-lg" />
                  <SkeletonText className="w-40 text-sm" />
                  <SkeletonText className="w-56 text-sm" />
                </div>
              </div>
              <SkeletonText className="w-64 text-sm" />
              <div className="flex gap-2">
                <Skeleton className="h-10 w-24" />
                <Skeleton className="h-10 w-20" />
                <Skeleton className="h-10 w-28" />
              </div>
            </div>
          ))}
        </div>
      </SettingsSection>
    </div>
  );
}
