import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { FactsLoading } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { detailsSection, placesSection, rolesSection } from "../customers-sections";

// A customer while it loads: its name (the API's) and its buttons, its details' rows, and its places' and people's
// sections in their words, with a row each.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader
          title={<TitleSkeleton />}
          actions={
            <>
              <ButtonSkeleton className="w-20" />
              <ButtonSkeleton className="w-24" />
              <ButtonSkeleton className="w-28" />
            </>
          }
        />
      }
    >
      <SettingsSection {...detailsSection}>
        <FactsLoading rows={5} />
      </SettingsSection>
      <SettingsSection {...placesSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label="Places" rows={[["w-14", "w-20"]]} wrap="description" />
      </SettingsSection>
      <SettingsSection {...rolesSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label="People" rows={[["w-20"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
