import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading, TitleSkeleton } from "../_settings/settings-header";
import { CalendarsHeader } from "./calendars-header";

// Your calendars while they load: the page's title and line, and one workspace's section with two connectors.
export default function Loading() {
  return (
    <SettingsLoading header={<CalendarsHeader />}>
      <SettingsSection id="calendars-loading" title={<TitleSkeleton />}>
        <ListSkeleton label="Your calendars" rows={[["w-20"], ["w-20"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
