import { FormSkeleton } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { newContactIntro } from "../contacts-sections";

// A new contact's form while the workspace's members load: its title and line, then its fields' rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="New contact">
          <p>{newContactIntro}</p>
        </SettingsHeader>
      }
    >
      <FormSkeleton labels={["Who is it?", "Name", "Job title", "Organization", "Emails", "Phone numbers", "Owner"]} />
    </SettingsLoading>
  );
}
