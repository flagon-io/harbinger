import { SkeletonText } from "@harbinger/ui/components/loading";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { actionsSection, customerSection, linesSection } from "./quote-sections";

// A quote while it loads: its title (the API's) and its line, its actions' section in its words with three buttons,
// its lines' with a table's rows, and its customer's.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-64" />
        </PageHeader>
      }
    >
      <SettingsSection {...actionsSection}>
        <div className="flex gap-2">
          <ButtonSkeleton className="w-20" />
          <ButtonSkeleton className="w-20" />
          <ButtonSkeleton className="w-20" />
        </div>
      </SettingsSection>
      <SettingsSection {...linesSection}>
        <div className="flex flex-col gap-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-14 w-full" />
        </div>
      </SettingsSection>
      <SettingsSection {...customerSection}>
        <Skeleton className="h-32 w-full" />
      </SettingsSection>
    </SettingsLoading>
  );
}
