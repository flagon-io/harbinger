import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { jobsLine, jobsSection } from "./jobs-sections";

// The jobs while they load: the page's title and its line, and the section in its words with the Dispatch and New job
// buttons, the filters' field, selects and button, and three rows, each a job's summary and its two lines.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Jobs">
          <p>{jobsLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection
        {...jobsSection}
        action={
          <div className="flex gap-2">
            <ButtonSkeleton className="w-24" />
            <ButtonSkeleton className="w-24" />
          </div>
        }
      >
        <div className="flex flex-wrap gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-32" />
          <Skeleton className="h-9 w-40" />
          <Skeleton className="h-9 w-20" />
        </div>
        <ListSkeleton label="Jobs" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
