import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsLoading,
} from "@/app/(account)/settings/_settings/settings-header";

import { directorySyncSection, needsSection, providerSection, SsoHeader } from "./sso-header";

// Authentication security while it loads, as an owner sees a connection: the page's title and line, what single
// sign-on needs, a row each, the identity provider's facts in their words, with its actions, and directory sync's
// tokens.
export default function Loading() {
  return (
    <SettingsLoading header={<SsoHeader />}>
      <SettingsSection {...needsSection}>
        <ListSkeleton label="What single sign-on needs" rows={[["w-32"], []]} />
      </SettingsSection>
      <SettingsSection
        {...providerSection}
        action={
          <>
            <ButtonSkeleton className="w-40" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton />
          </>
        }
      >
        <FactsSkeleton terms={["Protocol", "Issuer URL", "Client ID", "Redirect URI", "Status"]} />
      </SettingsSection>
      <SettingsSection {...directorySyncSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label="Directory sync tokens" rows={[[]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
