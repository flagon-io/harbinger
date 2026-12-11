import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { scheduleLine } from "./schedule-sections";

// The schedule while it loads: the page's title and its line, the day's heading and its zone with the buttons between
// days, to the resources and to book, then the board: its hours' row and three resources' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Schedule">
          <p>{scheduleLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection
        id="schedule-day"
        title={<SkeletonText className="w-64" />}
        description={<SkeletonText className="w-40" />}
        action={
          <div className="flex flex-wrap gap-2">
            <ButtonSkeleton className="w-24" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton className="w-28" />
            <ButtonSkeleton className="w-28" />
          </div>
        }
      >
        <div className="overflow-hidden rounded-lg border">
          <Skeleton className="h-8 rounded-none" />
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex h-16 border-t">
              <div className="flex w-40 shrink-0 items-center border-r px-3">
                <SkeletonText className="w-28" />
              </div>
              <div className="flex-1 bg-muted/60" />
            </div>
          ))}
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
