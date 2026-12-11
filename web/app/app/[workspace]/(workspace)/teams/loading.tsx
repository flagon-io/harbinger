import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

// The teams while they load: the page's title, its line (which names the workspace) in its type, and the section in
// its words with the New team button, the filter's field and button, and three rows, each a team's name and its line.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Teams">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-1/2 sm:hidden" />
        </PageHeader>
      }
    >
      <SettingsSection
        id="teams"
        title="All teams"
        description="Everyone in the workspace sees every team, and who's in it."
        action={<ButtonSkeleton className="w-28" />}
      >
        <div className="flex gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-20" />
        </div>
        <ListSkeleton label="Teams" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
