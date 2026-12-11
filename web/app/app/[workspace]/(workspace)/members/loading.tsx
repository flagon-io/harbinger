import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

// The members while they load: the page's title, its line (which names the workspace) as lines in its type, and the
// People section in its words, with three rows, each an avatar, a role menu and Remove.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Members">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-full sm:hidden" />
          <SkeletonText className="w-1/3" />
        </PageHeader>
      }
    >
      <SettingsSection id="members" title="People" description="Each with their role, and when they joined.">
        <ListSkeleton
          label="Members"
          rows={[
            ["w-8", "w-20"],
            ["w-8", "w-20"],
            ["w-8", "w-20"],
          ]}
          icon="size-8 rounded-full"
          wrap="description"
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
