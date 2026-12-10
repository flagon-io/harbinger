import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { WebhooksHeader, webhooksSection } from "./webhooks-header";

// The webhooks while they load, as an owner or admin sees them: the page's words, the add button, and two rows.
export default function Loading() {
  return (
    <SettingsLoading header={<WebhooksHeader />}>
      <SettingsSection {...webhooksSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label={webhooksSection.title} rows={[["w-20"], ["w-20"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
