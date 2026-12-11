import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { newCustomerIntro } from "../customers-sections";

// A new customer's form while the workspace's members load: its title and line, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="New customer">
          <p>{newCustomerIntro}</p>
        </PageHeader>
      }
    >
      <FormSkeleton labels={["Held by", "Name", "Currency", "Owner"]} />
    </SettingsLoading>
  );
}
