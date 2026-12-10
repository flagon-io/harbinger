import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { GeneralHeader } from "../general-header";
import { WorkspaceFormSkeleton } from "../workspace-form-skeleton";

// The workspace's General page while it loads: the page's words, the name and address form drawn by its own
// skeleton (what's said of it depends on your role), then the danger zone in its words, with an owner's two rows
// (leaving, deleting) whose words also wait on your role.
export default function Loading() {
  return (
    <SettingsLoading header={<GeneralHeader />}>
      <SettingsSection id="workspace" title="Name and address" description={<SkeletonText className="w-80" />}>
        <WorkspaceFormSkeleton />
      </SettingsSection>
      <SettingsSection id="danger" title="Danger zone" destructive>
        <ListSkeleton label="Danger zone" rows={[["w-16"], ["w-18"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
