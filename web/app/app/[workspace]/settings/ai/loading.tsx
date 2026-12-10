import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { AIHeader, assistantSection, modelSection } from "./ai-header";

// The AI page while it loads: its words, the assistant's section, whose words wait on your role, and the model's,
// with its Save.
export default function Loading() {
  return (
    <SettingsLoading header={<AIHeader />}>
      <SettingsSection {...assistantSection} description={<SkeletonText className="w-80" />}>
        <SkeletonText className="w-48" />
      </SettingsSection>
      <SettingsSection {...modelSection}>
        <SkeletonText className="w-64" />
        <div className="flex justify-end">
          <ButtonSkeleton />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
