import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { objectsSection } from "./object-sections";

// The objects while they load: the page's title, its line (which names the workspace) in its type, and the section in
// its words with the New object button and three rows, each an object's name and its line.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Objects">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-1/2 sm:hidden" />
        </PageHeader>
      }
    >
      <SettingsSection {...objectsSection} action={<ButtonSkeleton className="w-28" />}>
        <ListSkeleton label="Objects" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
