import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { withAccessSection } from "./apps-sections";

// The workspace's apps while they load, as an owner or admin sees them: the page's title, its line (which names the
// workspace) in its type, and the section in its words with one app's heading over two members' rows, each with its
// Remove.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Authorized apps">
          <SkeletonText className="w-80 max-w-full" />
        </PageHeader>
      }
    >
      <SettingsSection {...withAccessSection}>
        <div className="flex flex-col gap-2">
          <SkeletonText className="w-48 text-sm" />
          <ListSkeleton label="Members who authorized an app" rows={[["w-20"], ["w-20"]]} />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
