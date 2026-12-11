import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ListSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { detailsSection, membersSection } from "./team-sections";

// A team while it loads: its name (the API's) and its line, its members' section in its words with two rows, each an
// avatar and its actions, and its details' section heading.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-2/3" />
        </PageHeader>
      }
    >
      <SettingsSection {...membersSection}>
        <ListSkeleton
          label="Team members"
          rows={[
            ["w-8", "w-20"],
            ["w-8", "w-20"],
          ]}
          icon="size-8 rounded-full"
          wrap="description"
        />
      </SettingsSection>
      <SettingsSection {...detailsSection}>
        <SkeletonText className="w-full sm:max-w-md" />
      </SettingsSection>
    </SettingsLoading>
  );
}
