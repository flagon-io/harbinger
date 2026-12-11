import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { availabilitySection, detailsSection } from "./item-sections";

/** A field while it loads: its label's line, then its control's box, at its size. */
function FieldSkeleton({ className = "h-9 w-full sm:max-w-md" }: { className?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <SkeletonText className="w-24" />
      <Skeleton className={className} />
    </div>
  );
}

// An item while it loads: its name (the API's) and its line, its details' section in its words with its fields, and
// its availability's with its switch.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-64" />
        </PageHeader>
      }
    >
      <SettingsSection {...detailsSection}>
        <FieldSkeleton className="h-9 w-56" />
        <FieldSkeleton />
        <FieldSkeleton className="h-20 w-full" />
        <div className="grid gap-4 sm:grid-cols-3">
          <FieldSkeleton className="h-9 w-full" />
          <FieldSkeleton className="h-9 w-full" />
          <FieldSkeleton className="h-9 w-full" />
        </div>
        <FieldSkeleton className="h-9 w-40" />
      </SettingsSection>
      <SettingsSection {...availabilitySection}>
        <SkeletonText className="w-56" />
      </SettingsSection>
    </SettingsLoading>
  );
}
