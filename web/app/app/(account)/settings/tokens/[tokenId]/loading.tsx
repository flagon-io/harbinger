import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  FactsSkeleton,
  ListSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "../../_settings/settings-header";
import { scopesSection, tokenSection } from "./token-sections";

// A token while it loads: its name, the Token section with its button and its four facts, each in its words
// (lib/skeletons.test.ts keeps them the page's), then its scopes, a row for the one most tokens hold.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...tokenSection} action={<ButtonSkeleton className="w-18" />}>
        <FactsSkeleton terms={["Token", "Created", "Last used", "Expires"]} />
      </SettingsSection>
      <SettingsSection {...scopesSection}>
        <ListSkeleton label="Scopes" rows={[[]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
