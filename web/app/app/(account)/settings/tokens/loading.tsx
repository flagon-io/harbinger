import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { TokensHeader, tokensSection } from "./tokens-header";

// Your tokens while they load: the page's words, the generate button, and two rows, each with its Revoke.
export default function Loading() {
  return (
    <SettingsLoading header={<TokensHeader />}>
      <SettingsSection {...tokensSection} action={<ButtonSkeleton className="w-44" />}>
        <ListSkeleton label={tokensSection.title} rows={[["w-18"], ["w-18"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
