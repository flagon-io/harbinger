import { SkeletonText } from "@harbinger/ui/components/loading";
import { PageHeader } from "@harbinger/ui/components/page-header";

import { SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "../../../_quotes/form-skeleton";
import { formParts } from "../../quotes-sections";

// A draft's form while the page loads: its title (the API's) and line, then its parts' headings over their fields.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-64" />
        </PageHeader>
      }
    >
      <div className="max-w-3xl">
        <FormSkeleton parts={formParts} />
      </div>
    </SettingsLoading>
  );
}
