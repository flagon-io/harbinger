import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "../../_settings/settings-header";
import { appSection, scopesSection, workspacesSection } from "./app-sections";

// An authorized app while it loads: its name, the App section with its button and its three facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes and its workspaces, two rows each, as most apps ask
// for.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...appSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Published by", "Authorized", "Last used"]} />
      </SettingsSection>
      <SettingsSection {...scopesSection}>
        <ListSkeleton label="Scopes" rows={[["w-20"], ["w-20"]]} />
      </SettingsSection>
      <SettingsSection {...workspacesSection}>
        <ListSkeleton label="Workspaces" rows={[["w-20"], ["w-20"]]} icon="size-5 rounded-sm" />
      </SettingsSection>
    </SettingsLoading>
  );
}
