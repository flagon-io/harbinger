import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { SessionsHeader, sessionsSection } from "./sessions-header";

// Sessions while they load: the page's words, signing out the others, and two rows (this browser, with its Details
// alone, and most people's one other, which can be revoked too).
export default function Loading() {
  return (
    <SettingsLoading header={<SessionsHeader />}>
      <SettingsSection {...sessionsSection} action={<ButtonSkeleton className="w-40" />}>
        <ListSkeleton label={sessionsSection.title} rows={[["w-18"], ["w-18", "w-18"]]} wrap="title" />
      </SettingsSection>
    </SettingsLoading>
  );
}
