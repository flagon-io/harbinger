import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";

// A deal's form while the deal and what it points at load: its title, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading header={<PageHeader title={<TitleSkeleton />} />}>
      <FormSkeleton labels={["Name", "Stage", "Value", "Expected close", "Customer", "Contacts", "Owner", "Notes"]} />
    </SettingsLoading>
  );
}
