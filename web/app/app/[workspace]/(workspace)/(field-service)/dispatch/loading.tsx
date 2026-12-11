import { SkeletonText } from "@harbinger/ui/components/loading";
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
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center gap-2">
          <div className="me-auto flex flex-col gap-1">
            <SkeletonText className="w-64" />
            <SkeletonText className="w-40" />
          </div>
          <ButtonSkeleton className="w-24" />
          <ButtonSkeleton className="w-16" />
          <ButtonSkeleton className="w-16" />
          <ButtonSkeleton className="w-20" />
        </div>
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
          <div className="flex shrink-0 flex-col gap-3 xl:w-72">
            <h2 className="text-base font-semibold">{waitingSection.title}</h2>
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        </div>
      </div>
    </SettingsLoading>
  );
}
