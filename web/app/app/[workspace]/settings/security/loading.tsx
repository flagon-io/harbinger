import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { needsSection, SsoHeader } from "./sso-header";

// Authentication security while it loads: the page's title and line, and what it needs in its words, a row each.
export default function Loading() {
  return (
    <SettingsLoading header={<SsoHeader />}>
      <SettingsSection {...needsSection}>
        <ListSkeleton label="What single sign-on needs" rows={[["w-32"], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
