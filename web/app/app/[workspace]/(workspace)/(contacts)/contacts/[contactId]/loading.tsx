import { SettingsSection } from "@harbinger/ui/components/settings-section";

import {
  ButtonSkeleton,
  ListSkeleton,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { FactsLoading } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { customersSection, detailsSection } from "../contacts-sections";

// A contact while it loads: its name (the API's) and its buttons, its details' rows, and its customers' section in
// its words with a row.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader
          title={<TitleSkeleton />}
          actions={
            <>
              <ButtonSkeleton className="w-20" />
              <ButtonSkeleton className="w-36" />
            </>
          }
        />
      }
    >
      <SettingsSection {...detailsSection}>
        <FactsLoading rows={6} />
      </SettingsSection>
      <SettingsSection {...customersSection}>
        <ListSkeleton label="Customers" rows={[[]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
