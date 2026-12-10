import { SettingsHeader, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FormSkeleton } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/form-skeleton";
import { editAgreementIntro, formParts } from "../../agreements-sections";

// An agreement's form while it loads: its title (the customer's name, the API's), its line, then its parts' headings
// over their fields.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title={<TitleSkeleton />}>
          <p>{editAgreementIntro}</p>
        </SettingsHeader>
      }
    >
      <div className="max-w-3xl">
        <FormSkeleton parts={formParts} />
      </div>
    </SettingsLoading>
  );
}
