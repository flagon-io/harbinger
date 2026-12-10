import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, FactsSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { AccountHeader, deleteSection, exportSection } from "./account-sections";

// The account page while it loads: its words, the facts' terms, the export as it is, and deleting with a skeleton
// where what it does to your workspaces will be.
export default function Loading() {
  return (
    <SettingsLoading header={<AccountHeader />}>
      <SettingsSection id="about" title="About your account">
        <FactsSkeleton terms={["Made", "Account ID"]} />
      </SettingsSection>
      <SettingsSection {...exportSection} action={<ButtonSkeleton />}>
        {null}
      </SettingsSection>
      <SettingsSection
        {...deleteSection}
        destructive
        description={<SkeletonText className="w-full max-w-136" />}
        action={<ButtonSkeleton className="w-32" />}
      >
        <ListSkeleton label="Your workspaces" icon="size-5 rounded-sm" rows={[[], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
