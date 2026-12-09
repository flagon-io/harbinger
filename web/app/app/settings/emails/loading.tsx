import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { MAX_EMAILS } from "@/lib/emails";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { EmailsHeader, emailsSection } from "./emails-header";

// Your addresses while they load: the page's words, the add button, and the primary's row, which has no buttons
// (most people have only it).
export default function Loading() {
  return (
    <SettingsLoading header={<EmailsHeader />}>
      <SettingsSection
        {...emailsSection}
        description={`Up to ${MAX_EMAILS}.`}
        action={<ButtonSkeleton className="w-24" />}
      >
        <ListSkeleton label={emailsSection.title} rows={[[]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
