import { SkeletonText } from "@harbinger/ui/components/loading";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";

// A contact's form while the contact loads: its title (the contact's name) and line, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-72" />
        </PageHeader>
      }
    >
      <FormSkeleton labels={["Name", "Job title", "Organization", "Emails", "Phone numbers", "Owner"]} />
    </SettingsLoading>
  );
}
