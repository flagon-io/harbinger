import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { accessTokenScopesSection, accessTokenSection } from "./access-token-sections";

// A workspace token while it loads: its name, the Token section with its button and its facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes, a row for the one most tokens hold.
export default function Loading() {
  return (
    <SettingsLoading header={<PageHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...accessTokenSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Token", "Made by", "Created", "Last used", "Expires"]} />
      </SettingsSection>
      <SettingsSection {...accessTokenScopesSection}>
        <ListSkeleton label="Scopes" rows={[[]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
