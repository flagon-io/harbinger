import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { lifetimeSection, TokenLifetimeHeader } from "./token-lifetime-header";

// The Token lifetime page while it loads: its words, its section, and its Save.
export default function Loading() {
  return (
    <SettingsLoading header={<TokenLifetimeHeader />}>
      <SettingsSection {...lifetimeSection}>
        <div className="flex justify-end">
          <ButtonSkeleton />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
