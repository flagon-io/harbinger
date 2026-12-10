import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { addAppsLine, sections } from "./apps-sections";

// Add apps while it loads: the page's title and line, and its sections in their words, each with rows of a name and
// its line.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="Add apps">
          <p>{addAppsLine}</p>
        </SettingsHeader>
      }
    >
      {(["bundles", "apps", "included"] as const).map((id) => (
        <SettingsSection key={id} id={id} title={sections[id].title} description={sections[id].description}>
          <ListSkeleton label={sections[id].title} rows={[[], [], []]} wrap="description" />
        </SettingsSection>
      ))}
    </SettingsLoading>
  );
}
