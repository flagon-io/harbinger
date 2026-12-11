import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { availabilitySection, closedSection, detailsSection } from "./resource-sections";

/** A field while it loads: its label's line, then its control's box, at its size. */
function FieldSkeleton({ className = "h-9 w-full sm:max-w-md" }: { className?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <SkeletonText className="w-24" />
      <Skeleton className={className} />
    </div>
  );
}

// A resource while it loads: its name (the API's) and its line, its details' section in its words with its fields and
// its week, its closed dates' with the field to add one, and its availability's with its switch.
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
        <FieldSkeleton />
        <FieldSkeleton />
        <FieldSkeleton />
        <Skeleton className="h-80 w-full" />
      </SettingsSection>
      <SettingsSection {...closedSection}>
        <SkeletonText className="w-72" />
        <FieldSkeleton className="h-9 w-44" />
      </SettingsSection>
      <SettingsSection {...availabilitySection}>
        <SkeletonText className="w-56" />
      </SettingsSection>
    </SettingsLoading>
  );
}
