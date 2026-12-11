import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { MessagingHeader, sendersSection, sendingSection, templatesSection } from "./messaging-header";

// Messaging while it loads: the page's words, then its senders and templates, two rows each.
export default function Loading() {
  return (
    <SettingsLoading header={<MessagingHeader />}>
      <SettingsSection {...sendingSection}>
        <ListSkeleton label={sendingSection.title} rows={[[]]} />
      </SettingsSection>
      <SettingsSection {...sendersSection} action={<ButtonSkeleton className="w-28" />}>
        <ListSkeleton
          label={sendersSection.title}
          rows={[
            ["w-14", "w-20"],
            ["w-14", "w-20"],
          ]}
        />
      </SettingsSection>
      <SettingsSection {...templatesSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton
          label={templatesSection.title}
          rows={[
            ["w-14", "w-20"],
            ["w-14", "w-20"],
          ]}
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
