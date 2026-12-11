import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { newDealIntro } from "../../sales-sections";

// A new deal's form while the pipelines and members load: its title and line, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="New deal">
          <p>{newDealIntro}</p>
        </PageHeader>
      }
    >
      <FormSkeleton labels={["Name", "Stage", "Value", "Expected close", "Customer", "Contacts", "Owner", "Notes"]} />
    </SettingsLoading>
  );
}
