import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { dispatchLine, waitingSection } from "./dispatch-sections";

// The dispatch board while it loads: the page's title and its line, the day's heading and its zone with the buttons
// between days and to the jobs, then the board, its hours' row and three technicians' rows, beside the jobs waiting
// for a visit, under their heading.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Dispatch">
          <p>{dispatchLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection
        id="dispatch-day"
        title={<SkeletonText className="w-64" />}
        description={<SkeletonText className="w-40" />}
        action={
          <>
            <ButtonSkeleton className="w-24" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton className="w-20" />
          </>
        }
      >
        <div className="flex flex-col gap-6 xl:flex-row">
          <div className="min-w-0 flex-1 overflow-hidden rounded-lg border">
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
          <div className="shrink-0 xl:w-72">
            <SettingsSection {...waitingSection}>
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </SettingsSection>
          </div>
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
