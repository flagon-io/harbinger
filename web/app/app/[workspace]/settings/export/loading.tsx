import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyContent, EmptyHeader } from "@harbinger/ui/components/ui/empty";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { exportSection, ImportExportHeader, importSection } from "./export-header";

// The Import and export page while it loads, as an owner sees it: its words, the export's line and button over two
// exports, then the import's place to choose an archive.
export default function Loading() {
  return (
    <SettingsLoading header={<ImportExportHeader />}>
      <SettingsSection {...exportSection}>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <SkeletonText className="w-80 max-w-full" />
          <ButtonSkeleton className="h-9 w-40" />
        </div>
        <ListSkeleton label={exportSection.title} rows={[["w-28"], ["w-28"]]} />
      </SettingsSection>
      <SettingsSection {...importSection}>
        <Empty className="border">
          <EmptyHeader>
            <Skeleton className="size-8 rounded-lg" />
            <SkeletonText className="w-48" />
            <SkeletonText className="w-72 max-w-full" />
          </EmptyHeader>
          <EmptyContent>
            <ButtonSkeleton className="w-36" />
          </EmptyContent>
        </Empty>
      </SettingsSection>
    </SettingsLoading>
  );
}
