import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { resourcesLine, resourcesSection } from "../schedule-sections";

// The resources while they load: the page's title and its line, and the section in its words with its buttons, the
// way back to the schedule and Add resource, and three rows, each a resource's name and its week.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Resources">
          <p>{resourcesLine}</p>
        </PageHeader>
      }
    >
      <SettingsSection
        {...resourcesSection}
        action={
          <div className="flex flex-wrap gap-2">
            <ButtonSkeleton className="w-24" />
            <ButtonSkeleton className="w-32" />
          </div>
        }
      >
        <ListSkeleton label="Resources" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
