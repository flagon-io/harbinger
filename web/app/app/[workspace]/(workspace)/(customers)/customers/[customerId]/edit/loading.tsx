import { SkeletonText } from "@harbinger/ui/components/loading";

import { SettingsHeader, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";

// A customer's form while the customer loads: its title (the customer's name) and line, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-80" />
        </SettingsHeader>
      }
    >
      <FormSkeleton labels={["Name", "Currency", "Owner"]} />
    </SettingsLoading>
  );
}
