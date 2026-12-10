import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading, TitleSkeleton } from "../_settings/settings-header";
import { ConnectedAccountsHeader } from "./connected-accounts-header";

// Your connected accounts while they load: the page's title and line, and one workspace's section with two
// connectors to link.
export default function Loading() {
  return (
    <SettingsLoading header={<ConnectedAccountsHeader />}>
      <SettingsSection id="connected-accounts-loading" title={<TitleSkeleton />}>
        <ListSkeleton label="Your connected accounts" rows={[["w-20"], ["w-20"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
