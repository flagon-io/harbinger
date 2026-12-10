import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { DomainsHeader, domainsSection } from "./domains-header";

// The domains while they load, as an owner sees them: the page's title and line, and the section in its words with
// the add button and two rows, each to verify and remove.
export default function Loading() {
  return (
    <SettingsLoading header={<DomainsHeader />}>
      <SettingsSection {...domainsSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton
          label="Domains"
          rows={[
            ["w-16", "w-18"],
            ["w-16", "w-18"],
          ]}
          wrap="description"
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
