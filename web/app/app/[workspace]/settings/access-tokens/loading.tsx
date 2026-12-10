import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { AccessTokensHeader, accessTokensSection } from "./access-tokens-header";

// The workspace's tokens while they load: the page's words, the generate button, and two rows, each with its Revoke.
export default function Loading() {
  return (
    <SettingsLoading header={<AccessTokensHeader />}>
      <SettingsSection {...accessTokensSection} action={<ButtonSkeleton className="w-44" />}>
        <ListSkeleton label={accessTokensSection.title} rows={[["w-18"], ["w-18"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
