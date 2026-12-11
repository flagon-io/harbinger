import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { WorkflowsHeader, runsSection, workflowsSection } from "./workflow-sections";

// The workflows while they load: the page's words, then each section in its own with three rows.
export default function Loading() {
  return (
    <SettingsLoading header={<WorkflowsHeader />}>
      <SettingsSection {...workflowsSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label="Workflows" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
      <SettingsSection {...runsSection}>
        <ListSkeleton label="Runs" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
