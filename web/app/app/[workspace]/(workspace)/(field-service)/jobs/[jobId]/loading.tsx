import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { linesSection, statusSection, visitSection } from "./job-sections";

/** A field while it loads: its label's line, then its control's box, at its size. */
function FieldSkeleton({ className = "h-9 w-full sm:max-w-md" }: { className?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <SkeletonText className="w-24" />
      <Skeleton className={className} />
    </div>
  );
}

// A job while it loads: its summary (the API's) and its line, its status's section in its words with two buttons, its
// visit's with the form's fields, and its lines' with two rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-64" />
        </PageHeader>
      }
    >
      <SettingsSection {...statusSection}>
        <div className="flex gap-2">
          <ButtonSkeleton className="w-24" />
          <ButtonSkeleton className="w-24" />
        </div>
      </SettingsSection>
      <SettingsSection {...visitSection}>
        <SkeletonText className="w-72" />
        <FieldSkeleton />
        <div className="grid gap-4 sm:grid-cols-2">
          <FieldSkeleton className="h-9 w-full" />
          <FieldSkeleton className="h-9 w-full" />
        </div>
      </SettingsSection>
      <SettingsSection {...linesSection}>
        <ListSkeleton label="Lines" rows={[[], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
