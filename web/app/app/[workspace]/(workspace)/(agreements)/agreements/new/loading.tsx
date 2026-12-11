import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/form-skeleton";
import { formParts, newAgreementIntro } from "../agreements-sections";

// A new agreement's form while the page loads: its title and line, then its parts' headings over their fields.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="New agreement">
          <p>{newAgreementIntro}</p>
        </PageHeader>
      }
    >
      <div className="max-w-3xl">
        <FormSkeleton parts={formParts} />
      </div>
    </SettingsLoading>
  );
}
